package api

import (
	"compress/gzip"
	"context"
	"crypto/rand"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"rokad/internal/auth"
	"rokad/internal/cal"
	"rokad/internal/device"
	"rokad/internal/mail"
	"rokad/internal/store"
)

type Config struct {
	Secure      bool
	Signups     bool
	Samples     bool
	VerifyEmail bool
	Mail        mail.Sender
	AwaitMail   bool
	Places      bool
	Hops        int
	PerMinute   int
	Zone        *time.Location
	Version     string
	Origins     []string
	Log         *slog.Logger
	Site        http.Handler
	Now         func() time.Time
}

type Server struct {
	store   *store.Store
	cfg     Config
	log     *slog.Logger
	now     func() time.Time
	routes  []Route
	handler http.Handler
	calls   *limiter
	tries   tally
	misses  tally
	guesses tally
	asks    tally
	mails   tally
	notices tally
	samples tally
	hashing chan struct{}
	postman chan struct{}
	decoy   string
	posted  sync.Map
	letters sync.WaitGroup
	pace    atomic.Int64
	seen    func(pattern string, status int, body []byte)
}

const (
	quarter     = 15 * time.Minute
	callTime    = 20 * time.Second
	sessionLife = 30 * 24 * time.Hour
	sessionStep = time.Hour
)

func New(st *store.Store, cfg Config) (*Server, error) {
	if cfg.Log == nil {
		cfg.Log = slog.New(slog.DiscardHandler)
	}
	if cfg.Zone == nil {
		cfg.Zone = time.UTC
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.PerMinute == 0 {
		cfg.PerMinute = 600
	}
	decoy, err := auth.HashPassword(rand.Text())
	if err != nil {
		return nil, err
	}
	s := &Server{
		store: st, cfg: cfg, log: cfg.Log, now: cfg.Now, routes: Routes(), decoy: decoy,
		calls:   newLimiter(cfg.PerMinute, time.Minute, cfg.Now),
		tries:   tally{st, "tries", 40, quarter, cfg.Now},
		misses:  tally{st, "misses", 8, quarter, cfg.Now},
		guesses: tally{st, "guesses", 10, quarter, cfg.Now},
		asks:    tally{st, "asks", 60, quarter, cfg.Now},
		mails:   tally{st, "mails", 20, time.Hour, cfg.Now},
		notices: tally{st, "notices", 30, time.Hour, cfg.Now},
		samples: tally{st, "samples", 10, time.Hour, cfg.Now},
		hashing: make(chan struct{}, runtime.NumCPU()),
		postman: make(chan struct{}, 1),
	}
	s.pace.Store(int64(900 * time.Millisecond))
	guard := http.NewCrossOriginProtection()
	for _, o := range cfg.Origins {
		if err := guard.AddTrustedOrigin(o); err != nil {
			return nil, err
		}
	}
	guard.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { writeError(w, errCrossSite) }))
	mux := http.NewServeMux()
	for _, r := range s.routes {
		mux.Handle(r.Pattern(), s.endpoint(r))
	}
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		if allowed := s.methods(r.URL.Path); len(allowed) > 0 {
			w.Header().Set("Allow", strings.Join(allowed, ", "))
			writeError(w, &apiError{Status: http.StatusMethodNotAllowed, Code: "wrong_method", Message: "This address does not accept that method."})
			return
		}
		writeError(w, errNoRoute)
	})
	if cfg.Site != nil {
		mux.Handle("/", cfg.Site)
	}
	s.handler = s.outer(guard.Handler(mux))
	return s, nil
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.handler.ServeHTTP(w, r) }

func (s *Server) Wait() { s.letters.Wait() }

func (s *Server) methods(path string) []string {
	var out []string
	for _, r := range s.routes {
		if matches(r.Path, path) && !slices.Contains(out, r.Method) {
			out = append(out, r.Method)
		}
	}
	return out
}

func matches(pattern, path string) bool {
	want, got := strings.Split(pattern, "/"), strings.Split(path, "/")
	if len(want) != len(got) {
		return false
	}
	for i, w := range want {
		if w != got[i] && !strings.HasPrefix(w, "{") {
			return false
		}
	}
	return true
}

type recorder struct {
	http.ResponseWriter
	status int
	bytes  int
	copy   []byte
	keep   bool
}

func (w *recorder) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *recorder) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	w.bytes += len(b)
	if w.keep {
		w.copy = append(w.copy, b...)
	}
	return w.ResponseWriter.Write(b)
}

func (s *Server) outer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		id := rand.Text()[:12]
		rec := &recorder{ResponseWriter: w}
		h := rec.Header()
		h.Set("X-Request-Id", id)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=()")
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self' 'wasm-unsafe-eval'; style-src 'self'; img-src 'self' data:; font-src 'self'; connect-src 'self'; manifest-src 'self'; worker-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
		if s.cfg.Secure {
			h.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		defer func() {
			if v := recover(); v != nil {
				if v == http.ErrAbortHandler {
					panic(v)
				}
				s.log.Error("panic", "id", id, "value", v, "stack", string(debug.Stack()))
				if rec.status == 0 {
					rec.Header().Del("Content-Encoding")
					writeError(rec, errInternal)
				}
			}
			if strings.HasPrefix(r.URL.Path, "/api/") {
				s.log.Info("request", "id", id, "method", r.Method, "route", r.Pattern, "status", rec.status, "bytes", rec.bytes, "ms", time.Since(started).Milliseconds())
			}
		}()
		next.ServeHTTP(rec, r)
	})
}

func (s *Server) endpoint(route Route) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if s.seen != nil {
			rec := &recorder{ResponseWriter: w, keep: true}
			defer func() { s.seen(route.Pattern(), rec.status, rec.copy) }()
			w = rec
		}
		ctx, cancel := context.WithTimeout(r.Context(), callTime)
		defer cancel()
		r = r.WithContext(ctx)
		c := &call{w: w, r: r, ip: s.address(r), today: cal.DateOf(s.now().In(s.cfg.Zone)), device: device.Name(r.UserAgent())}
		if s.cfg.Places {
			c.place = device.Place(r.Header)
		}
		defer func() {
			if c.posted && !s.cfg.AwaitMail {
				s.deliverSoon(ctx)
			}
		}()
		if wait, ok := s.calls.take(c.ip); !ok {
			writeError(w, tooMany(wait))
			return
		}
		if !route.Bare {
			if err := s.identify(c, route.Open); err != nil {
				s.fail(c, route, err)
				return
			}
		}
		r.Body = http.MaxBytesReader(w, r.Body, route.Limit)
		if route.Method == http.MethodGet && strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			w.Header().Set("Content-Encoding", "gzip")
			w.Header().Add("Vary", "Accept-Encoding")
			gz := &zipped{ResponseWriter: w, z: zips.Get().(*gzip.Writer)}
			gz.z.Reset(w)
			c.w = gz
			if err := route.serve(s, c); err != nil {
				s.fail(c, route, err)
			}
			gz.done()
			return
		}
		if err := route.serve(s, c); err != nil {
			s.fail(c, route, err)
		}
	})
}

var zips = sync.Pool{New: func() any {
	z, _ := gzip.NewWriterLevel(io.Discard, gzip.BestSpeed)
	return z
}}

type zipped struct {
	http.ResponseWriter
	z *gzip.Writer
}

func (g *zipped) WriteHeader(code int) {
	g.Header().Del("Content-Length")
	g.ResponseWriter.WriteHeader(code)
}

func (g *zipped) Write(b []byte) (int, error) { return g.z.Write(b) }

func (g *zipped) done() {
	g.z.Close()
	zips.Put(g.z)
}

func (s *Server) fail(c *call, route Route, err error) {
	e, known := asAPIError(err)
	if !known && !errors.Is(err, context.Canceled) {
		s.log.Error("failed", "id", c.w.Header().Get("X-Request-Id"), "route", route.Pattern(), "error", err.Error())
	}
	writeError(c.w, e)
}

func (s *Server) address(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if s.cfg.Hops == 0 {
		return host
	}
	chain := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	if at := len(chain) - s.cfg.Hops; at >= 0 {
		if ip := net.ParseIP(strings.TrimSpace(chain[at])); ip != nil {
			return ip.String()
		}
	}
	return host
}

func (s *Server) Sweep(ctx context.Context) error { return s.store.Sweep(ctx) }
