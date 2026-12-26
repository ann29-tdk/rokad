package api

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/url"
)

func gunzip(b []byte) ([]byte, error) {
	r, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	return io.ReadAll(r)
}

func encode(name, value string) string { return url.Values{name: {value}}.Encode() }

func escape(s string) string { return url.PathEscape(s) }
