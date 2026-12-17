package session

import (
	"io"
	"log"
	"strings"
	"testing"
	"time"
)

// TestSilentHeadUnitEndsSession: once the HU has pinged, silence past
// linkDeadAfter must end the session even though writes keep succeeding.
func TestSilentHeadUnitEndsSession(t *testing.T) {
	old := linkDeadAfter
	linkDeadAfter = 200 * time.Millisecond
	defer func() { linkDeadAfter = old }()

	rw := newHangConn(nil) // writes succeed, reads block until Close
	md := NewMD(rw, nil, log.New(io.Discard, "", 0))
	md.pingSeen.Store(true)
	md.lastRxUnix.Store(time.Now().UnixNano())
	done := make(chan error, 1)
	go func() { done <- md.Run() }()

	select {
	case err := <-done:
		if err == nil {
			t.Fatal("Run returned nil")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("session still running after the head unit went silent")
	}
	select {
	case err := <-md.errc:
		if !strings.Contains(err.Error(), "link dead") {
			t.Fatalf("want link dead error, got %v", err)
		}
	default:
	}
}

// TestWatchdogWaitsForFirstPing: the handshake can be slow, so silence
// before the first ping must not end the session.
func TestWatchdogWaitsForFirstPing(t *testing.T) {
	old := linkDeadAfter
	linkDeadAfter = 100 * time.Millisecond
	defer func() { linkDeadAfter = old }()

	rw := newHangConn(nil)
	md := NewMD(rw, nil, log.New(io.Discard, "", 0))
	done := make(chan error, 1)
	go func() { done <- md.Run() }()

	select {
	case err := <-done:
		t.Fatalf("session ended before any ping: %v", err)
	case <-time.After(500 * time.Millisecond):
	}
	rw.Close()
	<-done
}
