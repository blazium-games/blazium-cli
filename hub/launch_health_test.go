package hub

import (
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

func listenPort(t *testing.T, srv *httptest.Server) int {
	t.Helper()
	_, p, err := net.SplitHostPort(srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	n, _ := strconv.Atoi(p)
	return n
}

func closedPort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	return port
}

// remote_control can end up on the JustAMCP port when both share one HTTP server.
func TestWaitForAnyHealthUsesThePortThatAnswers(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	closed := closedPort(t)
	live := listenPort(t, srv)
	got, err := waitForAnyHealth("127.0.0.1", []int{closed, live}, "tok", 5*time.Second)
	if err != nil {
		t.Fatalf("waitForAnyHealth: %v", err)
	}
	if got != live {
		t.Fatalf("got port %d, want %d", got, live)
	}
}

func TestWaitForAnyHealthTimesOut(t *testing.T) {
	if _, err := waitForAnyHealth("127.0.0.1", []int{closedPort(t)}, "tok", 300*time.Millisecond); err == nil {
		t.Fatal("expected a timeout error")
	}
}
