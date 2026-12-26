package api

import (
	"context"
	"time"

	"rokad/internal/auth"
	"rokad/internal/store"
)

type tally struct {
	store *store.Store
	kind  string
	most  int64
	span  time.Duration
	now   func() time.Time
}

func (t tally) take(ctx context.Context, key string) error {
	now := t.now()
	times, started, err := t.store.Tally(ctx, t.name(key), now.UnixMilli(), now.Add(-t.span).UnixMilli())
	if err != nil {
		return err
	}
	return t.judge(times > t.most, started, now)
}

func (t tally) check(ctx context.Context, key string) error {
	now := t.now()
	times, started, err := t.store.TallySoFar(ctx, t.name(key), now.Add(-t.span).UnixMilli())
	if err != nil {
		return err
	}
	return t.judge(times >= t.most, started, now)
}

func (t tally) clear(ctx context.Context, key string) error {
	return t.store.ClearTally(ctx, t.name(key))
}

func (t tally) name(key string) string { return auth.Digest(t.kind + ":" + key) }

func (t tally) judge(full bool, started int64, now time.Time) error {
	if !full {
		return nil
	}
	left := time.UnixMilli(started).Add(t.span).Sub(now)
	return tooMany(max(1, int((left+time.Second-1)/time.Second)))
}
