package passkey

import (
	"encoding/binary"
	"errors"
	"math"
	"unicode/utf8"
)

const deepest = 8

var errCBOR = errors.New("the key data is not readable")

func decode(b []byte, depth int) (value any, rest []byte, err error) {
	if len(b) == 0 || depth > deepest {
		return nil, nil, errCBOR
	}
	kind, small := b[0]>>5, b[0]&31
	if kind == 7 {
		switch small {
		case 20, 21:
			return small == 21, b[1:], nil
		case 22:
			return nil, b[1:], nil
		}
		return nil, nil, errCBOR
	}
	n, b, err := count(small, b[1:])
	if err != nil {
		return nil, nil, err
	}
	switch kind {
	case 0:
		return int64(n), b, nil
	case 1:
		return -1 - int64(n), b, nil
	case 2, 3:
		if n > uint64(len(b)) {
			return nil, nil, errCBOR
		}
		if kind == 2 {
			return b[:n], b[n:], nil
		}
		if !utf8.Valid(b[:n]) {
			return nil, nil, errCBOR
		}
		return string(b[:n]), b[n:], nil
	case 4:
		if n > uint64(len(b)) {
			return nil, nil, errCBOR
		}
		items := make([]any, n)
		for i := range items {
			if items[i], b, err = decode(b, depth+1); err != nil {
				return nil, nil, err
			}
		}
		return items, b, nil
	case 5:
		if n > uint64(len(b))/2 {
			return nil, nil, errCBOR
		}
		pairs := make(map[any]any, n)
		for range n {
			var key, item any
			if key, b, err = decode(b, depth+1); err != nil {
				return nil, nil, err
			}
			switch key.(type) {
			case int64, string:
			default:
				return nil, nil, errCBOR
			}
			if _, twice := pairs[key]; twice {
				return nil, nil, errCBOR
			}
			if item, b, err = decode(b, depth+1); err != nil {
				return nil, nil, err
			}
			pairs[key] = item
		}
		return pairs, b, nil
	}
	return nil, nil, errCBOR
}

func count(small byte, b []byte) (uint64, []byte, error) {
	if small < 24 {
		return uint64(small), b, nil
	}
	if small > 27 {
		return 0, nil, errCBOR
	}
	size := 1 << (small - 24)
	if len(b) < size {
		return 0, nil, errCBOR
	}
	var wide [8]byte
	copy(wide[8-size:], b[:size])
	n := binary.BigEndian.Uint64(wide[:])
	if n > math.MaxInt64 {
		return 0, nil, errCBOR
	}
	return n, b[size:], nil
}
