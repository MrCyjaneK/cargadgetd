package control

import (
	"net"
	"testing"
	"time"
)

// TestListenWaitsForBusyPort: a port still held by an exiting daemon must
// be retried, not fail the start.
func TestListenWaitsForBusyPort(t *testing.T) {
	held, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := held.Addr().String()
	go func() {
		time.Sleep(600 * time.Millisecond)
		held.Close()
	}()
	s := New()
	start := time.Now()
	if err := s.Listen("tcp", addr); err != nil {
		t.Fatalf("Listen: %v", err)
	}
	defer s.Close()
	if time.Since(start) < 500*time.Millisecond {
		t.Fatal("Listen succeeded while the port was still held")
	}
}

// TestListenGivesUpAfterWait: a port that never frees still fails.
func TestListenGivesUpAfterWait(t *testing.T) {
	old := listenWait
	listenWait = 300 * time.Millisecond
	defer func() { listenWait = old }()
	held, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	if err := New().Listen("tcp", held.Addr().String()); err == nil {
		t.Fatal("Listen succeeded on a held port")
	}
}
