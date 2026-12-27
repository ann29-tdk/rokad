package main

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata"

	"rokad/internal/api"
	"rokad/internal/auth"
	"rokad/internal/mail"
	"rokad/internal/postgres"
	"rokad/internal/site"
	"rokad/internal/sqlite"
	"rokad/internal/store"
)

var version = "dev"

func main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "rokad:", err)
		os.Exit(1)
	}
}

func run(args []string, in io.Reader, out io.Writer) error {
	command := "serve"
	if len(args) > 0 {
		command = args[0]
	}
	switch command {
	case "serve":
		return serve()
	case "health":
		return health()
	case "openapi":
		e := json.NewEncoder(out)
		e.SetIndent("", "  ")
		return e.Encode(api.Describe(version))
	case "passwd":
		if len(args) != 2 {
			return errors.New("use: rokad passwd name@example.com, then type the new password")
		}
		return passwd(args[1], in, out)
	case "unlock":
		if len(args) != 2 {
			return errors.New("use: rokad unlock name@example.com, to sign in without the authenticator app")
		}
		return unlock(args[1], out)
	}
	return fmt.Errorf("unknown command %q, use serve, health, openapi, passwd or unlock", command)
}

func env(name, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(name)); v != "" {
		return v
	}
	return fallback
}

func enabled(name string, fallback bool) (bool, error) {
	switch strings.ToLower(env(name, "")) {
	case "":
		return fallback, nil
	case "on", "yes", "true", "1", "open":
		return true, nil
	case "off", "no", "false", "0", "closed":
		return false, nil
	}
	return false, fmt.Errorf("%s must be on or off", name)
}

func whole(name string, fallback int) (int, error) {
	n, err := strconv.Atoi(env(name, strconv.Itoa(fallback)))
	if err != nil || n < 0 {
		return 0, fmt.Errorf("%s must be a whole number", name)
	}
	return n, nil
}

func database(ctx context.Context) (*store.Store, string, error) {
	address := env("DATABASE_URL", "data/rokad.db")
	var db *sql.DB
	kind := "sqlite"
	if strings.HasPrefix(address, "postgres://") || strings.HasPrefix(address, "postgresql://") {
		var err error
		if db, err = postgres.Open(address); err != nil {
			return nil, "", errors.New("DATABASE_URL is not a valid Postgres address")
		}
		kind = "postgres"
	} else if env("VERCEL", "") != "" {
		return nil, "", errors.New("files do not last on Vercel, so DATABASE_URL must be a Postgres address")
	} else {
		address = strings.TrimPrefix(address, "sqlite:")
		if err := os.MkdirAll(filepath.Dir(address), 0o700); err != nil {
			return nil, "", err
		}
		db = sqlite.Open(address)
	}
	st := store.New(db, kind == "postgres")
	var err error
	for wait := 250 * time.Millisecond; wait < 9*time.Second; wait *= 2 {
		if err = st.Migrate(ctx); err == nil {
			return st, kind, nil
		}
		select {
		case <-ctx.Done():
			return nil, "", ctx.Err()
		case <-time.After(wait):
		}
	}
	st.Close()
	return nil, "", fmt.Errorf("the database is not ready: %w", err)
}

func named(version string) string {
	if commit := env("VERCEL_GIT_COMMIT_SHA", ""); len(commit) >= 7 {
		return commit[:7]
	}
	return version
}

func settings(log *slog.Logger) (cfg api.Config, err error) {
	var problems []error
	flag := func(name string, fallback bool) bool {
		v, err := enabled(name, fallback)
		problems = append(problems, err)
		return v
	}
	number := func(name string, fallback int) int {
		v, err := whole(name, fallback)
		problems = append(problems, err)
		return v
	}
	paused := env("VERCEL", "") != ""
	hops, verify := 0, "on"
	if paused {
		hops, verify = 1, "auto"
	}
	cfg = api.Config{
		Secure: flag("SECURE", true), Signups: flag("SIGNUPS", true), Samples: flag("SAMPLES", true), AwaitMail: flag("AWAIT_MAIL", paused), Places: paused,
		Hops: number("TRUSTED_HOPS", hops), PerMinute: number("PER_MINUTE", 600), Version: named(version), Log: log,
	}
	if v := env("ORIGINS", ""); v != "" {
		cfg.Origins = strings.Split(v, ",")
	}
	var zoneErr, mailErr error
	cfg.Zone, zoneErr = time.LoadLocation(env("TZ_NAME", "Asia/Kolkata"))
	cfg.Mail, mailErr = mail.Open(env("MAIL_URL", ""), env("MAIL_PASSWORD", ""), env("MAIL_FROM", ""), log)
	problems = append(problems, zoneErr)
	if env("VERIFY_EMAIL", verify) == "auto" {
		cfg.VerifyEmail = cfg.Mail != nil
		switch {
		case mailErr != nil:
			log.Error("email and sign-up codes are off", "error", mailErr.Error())
		case cfg.Mail == nil:
			log.Warn("sign-up codes are off until MAIL_URL is set")
		}
		return cfg, errors.Join(problems...)
	}
	problems = append(problems, mailErr)
	cfg.VerifyEmail = flag("VERIFY_EMAIL", true)
	if cfg.VerifyEmail && cfg.Mail == nil && mailErr == nil {
		problems = append(problems, errors.New("sign-up codes need MAIL_URL, or set VERIFY_EMAIL=off"))
	}
	return cfg, errors.Join(problems...)
}

func serve() error {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	cfg, err := settings(log)
	if err != nil {
		return err
	}
	st, kind, err := database(ctx)
	if err != nil {
		return err
	}
	defer st.Close()
	if cfg.Site, err = site.Built(); err != nil {
		return err
	}
	app, err := api.New(st, cfg)
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp", ":"+env("PORT", "8080"))
	if err != nil {
		return err
	}
	server := &http.Server{
		Handler: app, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 45 * time.Second,
		IdleTimeout: 2 * time.Minute, MaxHeaderBytes: 32 << 10, ErrorLog: slog.NewLogLogger(log.Handler(), slog.LevelWarn),
	}
	go sweep(ctx, app, log)
	failed := make(chan error, 1)
	go func() { failed <- server.Serve(listener) }()
	log.Info("ready", "address", listener.Addr().String(), "database", kind, "version", cfg.Version)
	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	log.Info("stopping")
	last, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	err = server.Shutdown(last)
	app.Wait()
	return errors.Join(err, app.Deliver(last))
}

func sweep(ctx context.Context, app *api.Server, log *slog.Logger) {
	tick := time.NewTicker(time.Hour)
	defer tick.Stop()
	for {
		if err := errors.Join(app.Sweep(ctx), app.Deliver(ctx)); err != nil && ctx.Err() == nil {
			log.Error("clean up failed", "error", err.Error())
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func health() error {
	client := http.Client{Timeout: 4 * time.Second}
	res, err := client.Get("http://127.0.0.1:" + env("PORT", "8080") + "/api/health")
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("health check answered %d", res.StatusCode)
	}
	return nil
}

func find(ctx context.Context, email string) (*store.Store, store.User, error) {
	st, _, err := database(ctx)
	if err != nil {
		return nil, store.User{}, err
	}
	user, err := st.UserByEmail(ctx, strings.ToLower(email))
	if err != nil {
		st.Close()
		return nil, store.User{}, fmt.Errorf("no account for %s", email)
	}
	return st, user, nil
}

func unlock(email string, out io.Writer) error {
	ctx := context.Background()
	st, user, err := find(ctx, email)
	if err != nil {
		return err
	}
	defer st.Close()
	if err := st.TurnOffSecond(ctx, user.ID); err != nil {
		return err
	}
	fmt.Fprintln(out, "The authenticator app is off. The password alone opens the account again.")
	return nil
}

func passwd(email string, in io.Reader, out io.Writer) error {
	ctx := context.Background()
	fmt.Fprint(out, "New password: ")
	line, err := bufio.NewReader(in).ReadString('\n')
	if err != nil && err != io.EOF {
		return err
	}
	password := strings.TrimRight(line, "\r\n")
	if len(password) < 8 {
		return errors.New("use at least 8 characters")
	}
	st, user, err := find(ctx, email)
	if err != nil {
		return err
	}
	defer st.Close()
	hash, err := auth.HashPassword(password)
	if err != nil {
		return err
	}
	if err := st.SetPassword(ctx, user.ID, hash, ""); err != nil {
		return err
	}
	fmt.Fprintln(out, "Password changed. Every device is signed out.")
	return nil
}
