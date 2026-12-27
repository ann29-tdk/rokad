package api

import (
	"encoding/json"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"

	"rokad/internal/cal"
	"rokad/internal/money"
)

type object = map[string]any

type schemas struct{ named object }

var (
	dateType  = reflect.TypeFor[cal.Date]()
	monthType = reflect.TypeFor[cal.Month]()
	moneyType = reflect.TypeFor[money.Paise]()
	fileType  = reflect.TypeFor[file]()
	rawType   = reflect.TypeFor[raw]()
	jsonAny   = reflect.TypeFor[json.RawMessage]()
)

func (s *schemas) of(t reflect.Type) object {
	if in, ok := reflect.Zero(t).Interface().(interface{ inner() reflect.Type }); ok {
		return s.of(in.inner())
	}
	switch t {
	case dateType:
		return object{"type": "string", "format": "date"}
	case monthType:
		return object{"type": "string", "pattern": `^\d{4}-\d{2}$`}
	case moneyType:
		return object{"type": "integer", "format": "int64", "description": "Paise. 100 is one rupee."}
	case jsonAny:
		return object{}
	}
	switch t.Kind() {
	case reflect.Pointer:
		inner := s.of(t.Elem())
		if kind, ok := inner["type"].(string); ok {
			out := object{}
			for k, v := range inner {
				out[k] = v
			}
			out["type"] = []string{kind, "null"}
			return out
		}
		return object{"anyOf": []object{inner, {"type": "null"}}}
	case reflect.Slice:
		return object{"type": "array", "items": s.of(t.Elem())}
	case reflect.Map:
		return object{"type": "object", "additionalProperties": s.of(t.Elem())}
	case reflect.Bool:
		return object{"type": "boolean"}
	case reflect.Int, reflect.Int64:
		return object{"type": "integer"}
	case reflect.String:
		return object{"type": "string"}
	case reflect.Struct:
		name := strings.ToUpper(t.Name()[:1]) + t.Name()[1:]
		if _, ok := s.named[name]; !ok {
			s.named[name] = object{}
			properties, required := object{}, []string{}
			s.fields(t, properties, &required)
			s.named[name] = object{"type": "object", "properties": properties, "required": required, "additionalProperties": false}
		}
		return object{"$ref": "#/components/schemas/" + name}
	}
	return object{}
}

func (s *schemas) fields(t reflect.Type, properties object, required *[]string) {
	for i := range t.NumField() {
		f := t.Field(i)
		if f.Anonymous {
			s.fields(f.Type, properties, required)
			continue
		}
		name, rest, _ := strings.Cut(f.Tag.Get("json"), ",")
		if name == "" || name == "-" {
			continue
		}
		properties[name] = s.of(f.Type)
		if !strings.Contains(rest, "omitempty") && !strings.HasPrefix(f.Type.Name(), "opt[") {
			*required = append(*required, name)
		}
	}
}

func parameters(t reflect.Type, s *schemas) (params []object, body bool) {
	params = []object{}
	if t.Kind() != reflect.Struct {
		return params, t == rawType
	}
	for i := range t.NumField() {
		f := t.Field(i)
		if name := f.Tag.Get("path"); name != "" {
			params = append(params, object{"name": name, "in": "path", "required": true, "schema": s.of(f.Type)})
		} else if name := f.Tag.Get("query"); name != "" {
			kind := f.Type
			if kind.Kind() == reflect.Pointer {
				kind = kind.Elem()
			}
			params = append(params, object{"name": name, "in": "query", "required": false, "schema": s.of(kind)})
		} else {
			body = true
		}
	}
	return params, body
}

var statusOf = sync.OnceValue(func() map[string]int {
	out := map[string]int{"bad_json": 400, "not_json": 415, "invalid": 422, "wrong_code": 422, "unreadable": 422, "email_taken": 409, "too_many": 429, "too_large": 413}
	for _, e := range []*apiError{errNotFound, errSignedOut, errWrongLogin, errClosed, errSampleOnly, errNoSamples, errMail, errCodeGone, errCodeStart, errPasskey, errNewPasskey, errScanGone, errBusy, errInternal, errCrossSite} {
		out[e.Code] = e.Status
	}
	for _, m := range storeErrors {
		out[m.to.Code] = m.to.Status
	}
	return out
})

func (r Route) takesJSON() bool {
	_, body := parameters(r.In, &schemas{named: object{}})
	return body && r.In != rawType
}

func (r Route) allCodes() []string {
	all := slices.Clone(r.Codes)
	if !r.Open {
		all = append(all, "signed_out")
	}
	if r.takesJSON() {
		all = append(all, "bad_json", "not_json", "too_large")
	}
	return all
}

func Describe(version string) object {
	s := &schemas{named: object{}}
	paths := object{}
	failure := s.of(reflect.TypeFor[errorBody]())
	for _, r := range Routes() {
		params, body := parameters(r.In, s)
		op := object{"summary": r.Summary, "tags": []string{r.Group}, "parameters": params, "operationId": operation(r)}
		if body {
			media, schema := jsonType, object{}
			if r.In == rawType {
				media, schema = "text/csv", object{"type": "string"}
			} else {
				schema = s.of(r.In)
			}
			op["requestBody"] = object{"required": true, "content": object{media: object{"schema": schema}}}
		}
		good := object{"description": http.StatusText(r.Status)}
		switch {
		case r.Out == fileType && strings.HasSuffix(r.Path, ".csv"):
			good["content"] = object{"text/csv": object{"schema": object{"type": "string"}}}
		case r.Out == fileType:
			good["content"] = object{jsonType: object{"schema": object{"type": "object"}}}
		case r.Status != http.StatusNoContent:
			good["content"] = object{jsonType: object{"schema": s.of(r.Out)}}
		}
		responses := object{strconv.Itoa(r.Status): good}
		byStatus := map[int][]string{}
		for _, code := range r.allCodes() {
			byStatus[statusOf()[code]] = append(byStatus[statusOf()[code]], code)
		}
		for status, codes := range byStatus {
			responses[strconv.Itoa(status)] = object{"description": strings.Join(codes, ", "), "content": object{jsonType: object{"schema": failure}}}
		}
		op["responses"] = responses
		if r.Open {
			op["security"] = []object{}
		}
		at, ok := paths[r.Path].(object)
		if !ok {
			at = object{}
			paths[r.Path] = at
		}
		at[strings.ToLower(r.Method)] = op
	}
	return object{
		"openapi": "3.1.0",
		"info":    object{"title": "Rokad API", "version": version, "description": "Amounts are whole paise. Dates are YYYY-MM-DD and months are YYYY-MM. A month runs from payday to the day before the next payday. Any route can also answer 403 cross_site, 429 too_many or 500 server_error."},
		"paths":   paths,
		"components": object{
			"schemas":         s.named,
			"securitySchemes": object{"session": object{"type": "apiKey", "in": "cookie", "name": "rokad"}},
		},
		"security": []object{{"session": []string{}}},
	}
}

func operation(r Route) string {
	var b strings.Builder
	b.WriteString(strings.ToLower(r.Method))
	for part := range strings.SplitSeq(strings.TrimPrefix(r.Path, "/api/"), "/") {
		for piece := range strings.FieldsFuncSeq(part, func(c rune) bool { return strings.ContainsRune("{}-.", c) }) {
			b.WriteString(strings.ToUpper(piece[:1]) + piece[1:])
		}
	}
	return b.String()
}

func describe(s *Server, _ *call, _ none) (file, error) {
	body, err := json.MarshalIndent(Describe(s.cfg.Version), "", "  ")
	return file{Type: jsonType, Body: body}, err
}
