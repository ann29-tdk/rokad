package api

import (
	"crypto/rand"
	"errors"
	"math/big"
	"slices"
	"strconv"
	"strings"
	"time"

	"rokad/internal/auth"
	"rokad/internal/store"
)

const (
	scanLife = 3 * time.Minute
	scanCode = 26
	scanGone = "gone"
	byPhone  = "A device that was already signed in"
)

type scanOut struct {
	Key       string `json:"key"`
	Code      string `json:"code"`
	Number    int    `json:"number"`
	ExpiresAt int64  `json:"expires_at"`
}

func twoDigits() int {
	n, err := rand.Int(rand.Reader, big.NewInt(90))
	if err != nil {
		panic(err)
	}
	return int(n.Int64()) + 10
}

func numbers() []int {
	var out []int
	for len(out) < 3 {
		if n := twoDigits(); !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	return out
}

func startScan(s *Server, c *call, _ none) (scanOut, error) {
	if err := s.asks.take(c.r.Context(), c.ip); err != nil {
		return scanOut{}, err
	}
	some := numbers()
	out := scanOut{auth.NewToken(), store.NewID()[:scanCode], some[0], s.now().Add(scanLife).UnixMilli()}
	slices.Sort(some)
	choices := make([]string, len(some))
	for i, n := range some {
		choices[i] = strconv.Itoa(n)
	}
	return out, s.store.AddScan(c.r.Context(), store.Scan{
		Digest: auth.Digest(out.Key), Code: auth.Digest(out.Code), Device: c.device, Place: c.place, Number: out.Number, Choices: strings.Join(choices, " "), ExpiresAt: out.ExpiresAt,
	})
}

type scanKeyIn struct {
	Key string `json:"key"`
}

func (in *scanKeyIn) check(p *problems) {
	if in.Key == "" || len(in.Key) > 128 {
		p.add("key", "Start again.")
	}
}

type scanStateOut struct {
	State string      `json:"state"`
	User  *store.User `json:"user"`
}

func checkScan(s *Server, c *call, in scanKeyIn) (scanStateOut, error) {
	ctx, digest := c.r.Context(), auth.Digest(in.Key)
	n, err := s.store.Scan(ctx, digest)
	if err == nil && n.State != store.ScanApproved {
		return scanStateOut{State: n.State}, nil
	}
	if err == nil {
		n, err = s.store.TakeScan(ctx, digest)
	}
	if errors.Is(err, store.ErrNotFound) {
		return scanStateOut{State: scanGone}, nil
	}
	if err != nil {
		return scanStateOut{}, err
	}
	user, err := s.store.User(ctx, *n.User)
	if err != nil {
		return scanStateOut{}, err
	}
	return scanStateOut{store.ScanApproved, &user}, s.begin(c, user, s.opened(c, user, byPhone)...)
}

type scanCodeIn struct {
	Code string `json:"code"`
}

func checkScanCode(code string, p *problems) {
	if code == "" || len(code) > 64 {
		p.add("code", "Scan the code again.")
	}
}

func (in *scanCodeIn) check(p *problems) { checkScanCode(in.Code, p) }

type scanAskOut struct {
	Device    string `json:"device"`
	Place     string `json:"place"`
	Choices   []int  `json:"choices"`
	ExpiresAt int64  `json:"expires_at"`
}

func openScan(s *Server, c *call, in scanCodeIn) (scanAskOut, error) {
	if c.user.Sample {
		return scanAskOut{}, errSampleOnly
	}
	n, err := s.store.SeeScan(c.r.Context(), auth.Digest(in.Code))
	if err != nil {
		return scanAskOut{}, nothing(err, errScanGone)
	}
	out := scanAskOut{Device: n.Device, Place: n.Place, Choices: []int{}, ExpiresAt: n.ExpiresAt}
	for _, text := range strings.Fields(n.Choices) {
		choice, err := strconv.Atoi(text)
		if err != nil {
			return scanAskOut{}, err
		}
		out.Choices = append(out.Choices, choice)
	}
	return out, nil
}

type scanAnswerIn struct {
	Code   string `json:"code"`
	Number int    `json:"number"`
}

func (in *scanAnswerIn) check(p *problems) { checkScanCode(in.Code, p) }

type scanAnswerOut struct {
	Allowed bool `json:"allowed"`
}

func answerScan(s *Server, c *call, in scanAnswerIn) (scanAnswerOut, error) {
	if c.user.Sample {
		return scanAnswerOut{}, errSampleOnly
	}
	ctx, digest := c.r.Context(), auth.Digest(in.Code)
	n, err := s.store.SeeScan(ctx, digest)
	if err != nil {
		return scanAnswerOut{}, nothing(err, errScanGone)
	}
	state := store.ScanRefused
	if in.Number == n.Number {
		state = store.ScanApproved
	}
	_, err = s.store.AnswerScan(ctx, digest, state, c.user.ID)
	return scanAnswerOut{state == store.ScanApproved}, nothing(err, errScanGone)
}
