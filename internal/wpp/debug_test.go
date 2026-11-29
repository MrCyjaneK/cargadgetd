package wpp

import (
	"bytes"
	"encoding/hex"
	"io"
	"log"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/cargadgetd/cargadgetd/internal/cfg"
)

func TestDebugFrameHeads(t *testing.T) {
	cfg.SetForTest(t, func(c *cfg.Config) { c.Daemon.Debug = true })
	var buf bytes.Buffer
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })

	debugWPP("rx", idVersion, []byte{0x08, 0x06}, time.Millisecond)
	info := []byte("secret-pass")
	debugWPP("rx", idInfo, info, time.Millisecond)
	got := buf.String()
	if !strings.Contains(got, "bt rx id=version") || !strings.Contains(got, "head=0806") {
		t.Fatalf("version: %s", got)
	}
	if !strings.Contains(got, "bt rx id=info") || !strings.Contains(got, hex.EncodeToString(info)) {
		t.Fatalf("info: %s", got)
	}

	cfg.SetForTest(t, func(c *cfg.Config) { c.Daemon.Debug = false })
	buf.Reset()
	debugWPP("tx", idInfo, info, time.Millisecond)
	if buf.Len() != 0 {
		t.Fatalf("debug off: %s", buf.String())
	}
}

func TestWriteFrameLogsBody(t *testing.T) {
	cfg.SetForTest(t, func(c *cfg.Config) { c.Daemon.Debug = true })
	var buf bytes.Buffer
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })

	var out bytes.Buffer
	body := []byte("secret-pass")
	if err := writeFrame(&out, idInfo, body); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(out.Bytes(), body) {
		t.Fatalf("wire %x", out.Bytes())
	}
	if !strings.Contains(buf.String(), "bt tx id=info") || !strings.Contains(buf.String(), hex.EncodeToString(body)) {
		t.Fatalf("log: %s", buf.String())
	}
	if _, err := readFrame(bytes.NewReader(out.Bytes())); err != nil && err != io.EOF {
		t.Fatal(err)
	}
}
