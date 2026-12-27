package passkey

import (
	_ "embed"
	"strings"
	"sync"
)

//go:embed makers.tsv
var table string

var makers = sync.OnceValue(func() map[string]string {
	out := map[string]string{}
	for line := range strings.Lines(table) {
		id, name, _ := strings.Cut(strings.TrimSpace(line), "\t")
		out[id] = name
	}
	return out
})

func Maker(id string) string { return makers()[id] }
