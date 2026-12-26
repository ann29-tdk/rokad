package postgres

import (
	"errors"
	"net"
	"os"
	"testing"
	"time"
)

func TestSilentServerIsGivenUp(t *testing.T) {
	patience = 80 * time.Millisecond
	t.Cleanup(func() { patience = 25 * time.Second })
	silent, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer silent.Close()
	db, err := Open("postgres://u:p@" + silent.Addr().String() + "/x?sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var late net.Error
	if err := db.PingContext(t.Context()); !errors.As(err, &late) || !late.Timeout() {
		t.Errorf("a silent server gave %v", err)
	}
}

func TestTiredConnectionsAreReplaced(t *testing.T) {
	address := os.Getenv("TEST_POSTGRES")
	if address == "" {
		t.Skip("TEST_POSTGRES is not set")
	}
	rest = 150 * time.Millisecond
	t.Cleanup(func() { rest = 5 * time.Second })
	db, err := Open(address)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	line := func() (pid int) {
		t.Helper()
		if err := db.QueryRow("SELECT pg_backend_pid()").Scan(&pid); err != nil {
			t.Fatal(err)
		}
		return pid
	}
	first := line()
	if line() != first {
		t.Error("a connection in use was not kept")
	}
	time.Sleep(2 * rest)
	second := line()
	if second == first {
		t.Error("a connection that sat idle was used again")
	}

	other, err := Open(address)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	if _, err := other.Exec("SELECT pg_terminate_backend($1)", second); err != nil {
		t.Fatal(err)
	}
	time.Sleep(2 * rest)
	if line() == second {
		t.Error("a closed connection answered")
	}
}
