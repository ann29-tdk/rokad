package api

import (
	"bytes"
	"os"
	"regexp"
	"strings"
	"testing"
)

var fixtures = map[string]string{
	"month": "/api/months/2026-12", "year": "/api/years/2026", "entries": "/api/entries?month=2026-12&limit=20", "goals": "/api/goals", "bills": "/api/bills", "slips": "/api/slips",
}

func TestFixturesAreCurrent(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		if l.kind != "sqlite" {
			return
		}
		c := l.client()
		c.post("/api/sample", nil).is(201)
		for name, path := range fixtures {
			file := "../../../fixtures/" + name + ".json"
			got := number(c.get(path).Raw)
			if os.Getenv("UPDATE") != "" {
				if err := os.WriteFile(file, got, 0o644); err != nil {
					t.Fatal(err)
				}
				continue
			}
			want, err := os.ReadFile(file)
			if err != nil || !bytes.Equal(got, want) {
				t.Errorf("%s is out of date, run make fixtures", file)
			}
		}
	})
}

var marker = regexp.MustCompile(`"next":"[^"]+"`)

func number(raw []byte) []byte {
	raw = marker.ReplaceAll(raw, []byte(`"next":"more"`))
	seen := map[string]string{}
	return ids.ReplaceAllFunc(raw, func(b []byte) []byte {
		name, value, _ := strings.Cut(string(b), ":")
		if name == `"created_at"` {
			return []byte(name + ":0")
		}
		if seen[value] == "" {
			seen[value] = "id" + strings.Repeat("x", len(seen)+1)
		}
		return []byte(name + `:"` + seen[value] + `"`)
	})
}
