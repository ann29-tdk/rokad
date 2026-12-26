package postgres

import (
	"context"
	"database/sql/driver"
	"net"
	"time"
)

var (
	rest     = 5 * time.Second
	patience = 25 * time.Second
)

type line struct{ net.Conn }

func (l line) Read(b []byte) (int, error) {
	l.SetReadDeadline(time.Now().Add(patience))
	return l.Conn.Read(b)
}

type dialer struct{ net.Dialer }

func (d dialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	c, err := d.Dialer.DialContext(ctx, network, address)
	if err != nil {
		return nil, err
	}
	return line{c}, nil
}

func (d dialer) Dial(network, address string) (net.Conn, error) {
	return d.DialContext(context.Background(), network, address)
}

func (d dialer) DialTimeout(network, address string, timeout time.Duration) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	return d.DialContext(ctx, network, address)
}

type session interface {
	driver.Conn
	driver.ConnBeginTx
	driver.ConnPrepareContext
	driver.ExecerContext
	driver.NamedValueChecker
	driver.Pinger
	driver.QueryerContext
	driver.SessionResetter
	driver.Validator
}

type watched struct {
	session
	left time.Time
}

func (w *watched) IsValid() bool {
	w.left = time.Now()
	return w.session.IsValid()
}

func (w *watched) ResetSession(ctx context.Context) error {
	if time.Since(w.left) > rest {
		return driver.ErrBadConn
	}
	return w.session.ResetSession(ctx)
}

type fresh struct{ driver.Connector }

func (f fresh) Connect(ctx context.Context) (driver.Conn, error) {
	c, err := f.Connector.Connect(ctx)
	if err != nil {
		return nil, err
	}
	return &watched{session: c.(session)}, nil
}
