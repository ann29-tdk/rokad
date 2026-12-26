package postgres

import (
	"database/sql"
	"net"
	"net/url"
	"time"

	"github.com/lib/pq"
)

func Open(address string) (*sql.DB, error) {
	address, err := suited(address)
	if err != nil {
		return nil, err
	}
	connector, err := pq.NewConnector(address)
	if err != nil {
		return nil, err
	}
	connector.Dialer(dialer{net.Dialer{Timeout: 10 * time.Second}})
	db := sql.OpenDB(fresh{connector})
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	db.SetConnMaxIdleTime(time.Minute)
	db.SetConnMaxLifetime(30 * time.Minute)
	return db, nil
}

func suited(address string) (string, error) {
	u, err := url.Parse(address)
	if err != nil {
		return "", err
	}
	q := u.Query()
	q.Del("channel_binding")
	if !q.Has("binary_parameters") {
		q.Set("binary_parameters", "yes")
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}
