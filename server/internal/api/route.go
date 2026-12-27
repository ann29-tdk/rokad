package api

import (
	"encoding"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"strings"

	"rokad/internal/cal"
	"rokad/internal/store"
)

type Route struct {
	Method  string
	Path    string
	Group   string
	Summary string
	Open    bool
	Bare    bool
	Status  int
	Limit   int64
	Codes   []string
	In      reflect.Type
	Out     reflect.Type
	serve   func(s *Server, c *call) error
}

func (r Route) Pattern() string { return r.Method + " " + r.Path }

type call struct {
	w      http.ResponseWriter
	r      *http.Request
	user   store.User
	digest string
	today  cal.Date
	ip     string
	device string
	place  string
	posted bool
}

type none struct{}

type file struct {
	Type string
	Name string
	Body []byte
}

type raw []byte

type checker interface{ check(p *problems) }

type problems struct{ fields map[string]string }

func (p *problems) add(field, message string) {
	if p.fields == nil {
		p.fields = map[string]string{}
	}
	if _, ok := p.fields[field]; !ok {
		p.fields[field] = message
	}
}

type option func(*Route)

func open(r *Route) { r.Open = true }

func bare(r *Route) { r.Open, r.Bare = true, true }

func status(n int) option { return func(r *Route) { r.Status = n } }

func upTo(bytes int64) option { return func(r *Route) { r.Limit = bytes } }

func codes(c ...string) option { return func(r *Route) { r.Codes = append(r.Codes, c...) } }

const (
	kilobyte   = 1 << 10
	smallBody  = 64 * kilobyte
	jsonType   = "application/json"
	retryAfter = "Retry-After"
)

func on[In, Out any](pattern, group, summary string, do func(s *Server, c *call, in In) (Out, error), options ...option) Route {
	method, path, _ := strings.Cut(pattern, " ")
	r := Route{Method: method, Path: path, Group: group, Summary: summary, Status: http.StatusOK, Limit: smallBody, In: reflect.TypeFor[In](), Out: reflect.TypeFor[Out]()}
	if r.Out == reflect.TypeFor[none]() {
		r.Status = http.StatusNoContent
	}
	for _, o := range options {
		o(&r)
	}
	code := r.Status
	r.serve = func(s *Server, c *call) error {
		var in In
		if err := bind(c.r, &in); err != nil {
			return err
		}
		out, err := do(s, c, in)
		if err != nil {
			return err
		}
		if c.posted && s.cfg.AwaitMail {
			c.w.Header().Set(lettersHeader, "waiting")
		}
		return reply(c.w, code, out)
	}
	return r
}

func reply(w http.ResponseWriter, code int, out any) error {
	switch v := out.(type) {
	case none:
		w.WriteHeader(code)
		return nil
	case file:
		w.Header().Set("Content-Type", v.Type)
		if v.Name != "" {
			w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": v.Name}))
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(v.Body)))
		w.WriteHeader(code)
		w.Write(v.Body)
		return nil
	}
	body, err := json.Marshal(out)
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", jsonType)
	w.WriteHeader(code)
	w.Write(append(body, '\n'))
	return nil
}

func bind(r *http.Request, dst any) error {
	v := reflect.ValueOf(dst).Elem()
	if body, ok := dst.(*raw); ok {
		data, err := io.ReadAll(r.Body)
		*body = data
		return bodyError(err)
	}
	if v.Kind() != reflect.Struct || v.NumField() == 0 {
		return nil
	}
	var p problems
	query := r.URL.Query()
	hasBody := false
	for i := range v.NumField() {
		f := v.Type().Field(i)
		if name := f.Tag.Get("path"); name != "" {
			if err := set(v.Field(i), r.PathValue(name)); err != nil {
				return errNotFound
			}
			continue
		}
		if name := f.Tag.Get("query"); name != "" {
			fromQuery(v.Field(i), name, query, &p)
			continue
		}
		hasBody = true
	}
	if hasBody {
		if err := readJSON(r, dst); err != nil {
			return err
		}
	}
	if c, ok := dst.(checker); ok && p.fields == nil {
		c.check(&p)
	}
	if p.fields != nil {
		return invalid(p.fields)
	}
	return nil
}

func fromQuery(v reflect.Value, name string, query url.Values, p *problems) {
	text := strings.TrimSpace(query.Get(name))
	if text == "" {
		return
	}
	if err := set(v, text); err != nil {
		p.add(name, friendly(err))
	}
}

func friendly(err error) string {
	if errors.Is(err, cal.ErrDate) || errors.Is(err, cal.ErrMonth) {
		text := err.Error()
		return strings.ToUpper(text[:1]) + text[1:] + "."
	}
	return "This value is not valid."
}

var textType = reflect.TypeFor[encoding.TextUnmarshaler]()

func set(v reflect.Value, text string) error {
	if v.Kind() == reflect.Pointer {
		v.Set(reflect.New(v.Type().Elem()))
		return set(v.Elem(), text)
	}
	if v.CanAddr() && v.Addr().Type().Implements(textType) {
		return v.Addr().Interface().(encoding.TextUnmarshaler).UnmarshalText([]byte(text))
	}
	switch v.Kind() {
	case reflect.String:
		v.SetString(text)
		return nil
	case reflect.Bool:
		b, err := strconv.ParseBool(text)
		v.SetBool(b)
		return err
	case reflect.Int, reflect.Int64:
		n, err := strconv.ParseInt(text, 10, 64)
		v.SetInt(n)
		return err
	}
	return errors.New("unsupported parameter")
}

func readJSON(r *http.Request, dst any) error {
	if kind, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || kind != jsonType {
		return &apiError{Status: http.StatusUnsupportedMediaType, Code: "not_json", Message: "Send this request as application/json."}
	}
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(dst); err != nil {
		return decodeError(err)
	}
	if _, err := d.Token(); err != io.EOF {
		return badJSON("Send one JSON object.")
	}
	return nil
}

func decodeError(err error) error {
	var wrongType *json.UnmarshalTypeError
	switch {
	case errors.As(err, &wrongType) && wrongType.Field != "":
		return invalid(map[string]string{wrongType.Field: "This value is not valid."})
	case errors.Is(err, cal.ErrDate):
		return invalid(map[string]string{"date": friendly(err)})
	case errors.Is(err, cal.ErrMonth):
		return invalid(map[string]string{"month": friendly(err)})
	case strings.HasPrefix(err.Error(), "json: unknown field "):
		name := strings.Trim(strings.TrimPrefix(err.Error(), "json: unknown field "), `"`)
		return invalid(map[string]string{name: "This field is not known."})
	}
	if e := bodyError(err); e != err {
		return e
	}
	return badJSON("The request body is not valid JSON.")
}

func bodyError(err error) error {
	var large *http.MaxBytesError
	if errors.As(err, &large) {
		return &apiError{Status: http.StatusRequestEntityTooLarge, Code: "too_large", Message: "This is too large to accept."}
	}
	return err
}

type opt[T any] struct {
	Set   bool
	Value *T
}

func (o *opt[T]) UnmarshalJSON(b []byte) error {
	o.Set = true
	return json.Unmarshal(b, &o.Value)
}

func (o opt[T]) into(dst **T) {
	if o.Set {
		*dst = o.Value
	}
}

func (opt[T]) inner() reflect.Type { return reflect.TypeFor[*T]() }

func into[T any](v *T, dst *T) {
	if v != nil {
		*dst = *v
	}
}
