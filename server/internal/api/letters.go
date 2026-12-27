package api

import (
	"cmp"
	"context"
	"slices"
	"time"

	"rokad/internal/mail"
	"rokad/internal/store"
)

const (
	lettersAtOnce = 5
	letterHold    = 2 * time.Minute
	letterTime    = time.Minute
	lettersHeader = "X-Letters"
)

var letterWaits = []time.Duration{time.Minute, 5 * time.Minute, 30 * time.Minute, 2 * time.Hour, 6 * time.Hour, 12 * time.Hour}

func (s *Server) event(c *call) mail.Event {
	return mail.Event{Device: c.device, Place: c.place, When: s.now().In(s.cfg.Zone)}
}

func (s *Server) letter(c *call, user store.User, m mail.Message) []mail.Message {
	if s.cfg.Mail == nil || user.Email == "" {
		return nil
	}
	c.posted = true
	return []mail.Message{m}
}

func (s *Server) wanted(c *call, user store.User) bool {
	return s.cfg.Mail != nil && user.Email != "" && user.Notices && s.notices.take(c.r.Context(), user.Email) == nil
}

func (s *Server) opened(c *call, user store.User, how string) []mail.Message {
	if !s.wanted(c, user) {
		return nil
	}
	return s.letter(c, user, mail.SignedIn(user.Email, user.Name, how, s.event(c)))
}

func (s *Server) farewell(c *call, user store.User) store.Farewell {
	if !s.wanted(c, user) {
		return func([]store.Session) []mail.Message { return nil }
	}
	return func(ended []store.Session) []mail.Message {
		gone := make([]mail.Event, len(ended))
		for i, d := range ended {
			gone[i] = mail.Event{Device: cmp.Or(d.Device, unnamed), Place: d.Place}
		}
		return s.letter(c, user, mail.SignedOut(user.Email, user.Name, gone, s.event(c), len(ended) == 1 && ended[0].Here))
	}
}

func (s *Server) Deliver(ctx context.Context) error {
	if s.cfg.Mail == nil {
		return nil
	}
	select {
	case s.postman <- struct{}{}:
		defer func() { <-s.postman }()
	case <-ctx.Done():
		return ctx.Err()
	}
	marks := context.WithoutCancel(ctx)
	for {
		letters, err := s.store.TakeLetters(ctx, lettersAtOnce, letterHold)
		if err != nil || len(letters) == 0 {
			return err
		}
		slices.SortFunc(letters, func(a, b store.Letter) int { return cmp.Compare(a.CreatedAt, b.CreatedAt) })
		for _, l := range letters {
			failed := s.cfg.Mail.Send(ctx, l.Message)
			switch {
			case failed != nil && l.Tries <= len(letterWaits):
				s.log.Warn("a letter has to wait", "tries", l.Tries, "error", failed.Error())
				err = s.store.LetterLater(marks, l.ID, letterWaits[l.Tries-1])
			case failed != nil:
				s.log.Error("a letter could not be sent and is dropped", "tries", l.Tries, "error", failed.Error())
				err = s.store.LetterGone(marks, l.ID)
			default:
				err = s.store.LetterGone(marks, l.ID)
			}
			if err != nil {
				return err
			}
		}
	}
}

func (s *Server) deliverSoon(ctx context.Context) {
	s.letters.Go(func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), letterTime)
		defer cancel()
		if err := s.Deliver(ctx); err != nil {
			s.log.Error("letters are stuck", "error", err.Error())
		}
	})
}

func sendLetters(s *Server, c *call, _ none) (none, error) {
	return none{}, s.Deliver(c.r.Context())
}
