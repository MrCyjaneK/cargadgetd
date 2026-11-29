package session

import (
	"bytes"
	"io"
	"log"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/cargadgetd/cargadgetd/internal/cfg"
	"github.com/cargadgetd/cargadgetd/internal/frame"
)

func TestDebugPayloadPrefix(t *testing.T) {
	cfg.SetForTest(t, func(c *cfg.Config) { c.Daemon.Debug = true })
	var buf bytes.Buffer
	m := NewMD(nil, nil, log.New(&buf, "", 0))
	m.SetUSBBulk(true)
	m.debugUSBPayload("rx", 1, 0x08, []byte{0xaa, 0xbb}, true)
	if !strings.Contains(buf.String(), "usb rx ch=1") || strings.Contains(buf.String(), "wifi ") {
		t.Fatalf("usb: %s", buf.String())
	}

	buf.Reset()
	m.SetUSBBulk(false)
	m.debugUSBPayload("rx", 2, 0, []byte("secret-head"), true)
	got := buf.String()
	if !strings.Contains(got, "wifi rx ch=2") || !strings.Contains(got, "head=") || !strings.Contains(got, "7365637265742d68656164") {
		t.Fatalf("wifi: %s", got)
	}

	cfg.SetForTest(t, func(c *cfg.Config) { c.Daemon.Debug = false })
	buf.Reset()
	m.debugUSBPayload("rx", 2, 0, []byte("secret-head"), true)
	if buf.Len() != 0 {
		t.Fatalf("debug off: %s", buf.String())
	}
}

func TestDebugWifiWire(t *testing.T) {
	cfg.SetForTest(t, func(c *cfg.Config) { c.Daemon.Debug = true })
	var buf bytes.Buffer
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })

	debugWifiWire("rx", 3, 0x08, 20, 1500*time.Microsecond)
	if !strings.Contains(buf.String(), "wifi rx ch=3 flags=0x8 n=20") {
		t.Fatalf("rx: %s", buf.String())
	}

	a, b := net.Pipe()
	t.Cleanup(func() {
		_ = a.Close()
		_ = b.Close()
	})
	done := make(chan struct{})
	payload := []byte{0x01, 0x08, 0x00, 0x04, 1, 2, 3, 4}
	go func() {
		defer close(done)
		got := make([]byte, len(payload))
		_, _ = io.ReadFull(b, got)
	}()
	buf.Reset()
	if _, err := WrapWifi(a).Write(payload); err != nil {
		t.Fatal(err)
	}
	<-done
	if !strings.Contains(buf.String(), "wifi tx ch=1 flags=0x8 n=8") {
		t.Fatalf("tx: %s", buf.String())
	}
}

func TestAAWireLenCountsFragmentHeader(t *testing.T) {
	f := frame.Frame{Flags: frame.FlagFirst, Payload: []byte{1, 2, 3}}
	if aaWireLen(f) != 11 {
		t.Fatalf("first %d", aaWireLen(f))
	}
	f.Flags = frame.FlagBulk
	if aaWireLen(f) != 7 {
		t.Fatalf("bulk %d", aaWireLen(f))
	}
}
