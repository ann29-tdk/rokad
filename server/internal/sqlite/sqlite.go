package sqlite

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"net/url"
	"runtime"
	"strings"

	"github.com/mattn/go-sqlite3"
)

type numbered struct{ *sqlite3.SQLiteConn }

func rewrite(query string) string { return strings.ReplaceAll(query, "$", "?") }

func (c numbered) PrepareContext(ctx context.Context, query string) (driver.Stmt, error) {
	return c.SQLiteConn.PrepareContext(ctx, rewrite(query))
}

func (c numbered) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	return c.SQLiteConn.ExecContext(ctx, rewrite(query), args)
}

func (c numbered) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	return c.SQLiteConn.QueryContext(ctx, rewrite(query), args)
}

type connector struct {
	driver sqlite3.SQLiteDriver
	dsn    string
}

func (c *connector) Connect(context.Context) (driver.Conn, error) {
	conn, err := c.driver.Open(c.dsn)
	if err != nil {
		return nil, err
	}
	return numbered{conn.(*sqlite3.SQLiteConn)}, nil
}

func (c *connector) Driver() driver.Driver { return &c.driver }

func Open(path string) *sql.DB {
	options := url.Values{
		"_foreign_keys": {"on"}, "_journal_mode": {"WAL"}, "_busy_timeout": {"8000"},
		"_synchronous": {"NORMAL"}, "_txlock": {"immediate"},
	}
	db := sql.OpenDB(&connector{dsn: "file:" + (&url.URL{Path: path}).EscapedPath() + "?" + options.Encode()})
	db.SetMaxOpenConns(max(4, runtime.NumCPU()*2))
	db.SetMaxIdleConns(4)
	return db
}
