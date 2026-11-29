package session

import (
	"bytes"
	"errors"
	"log"
	"strings"
	"testing"

	"github.com/cargadgetd/cargadgetd/internal/cfg"
	"github.com/cargadgetd/cargadgetd/internal/frame"
)

func TestCaptureFollowsDebugLog(t *testing.T) {
	cfg.SetForTest(t, func(c *cfg.Config) { c.Daemon.Debug = true })
	var buf bytes.Buffer
	md := NewMD(nil, nil, log.New(&buf, "", 0))
	if err := md.unhandled("input", 3, 0x8005, []byte{0x08, 0x01}); err != nil {
		t.Fatal(err)
	}
	md.capturef("SENSOR", "NightData=day")
	s := buf.String()
	if !strings.Contains(s, "capture UNHANDLED input ch=3 msg=0x8005") {
		t.Fatalf("missing capture UNHANDLED:\n%s", s)
	}
	if !strings.Contains(s, "capture SENSOR NightData=day") {
		t.Fatalf("missing SENSOR:\n%s", s)
	}
}

func TestCaptureOffWithoutDebug(t *testing.T) {
	cfg.SetForTest(t, nil)
	var buf bytes.Buffer
	md := NewMD(nil, nil, log.New(&buf, "", 0))
	md.capturef("SENSOR", "NightData=day")
	if buf.Len() != 0 {
		t.Fatalf("debug off wrote %q", buf.String())
	}
}

func TestDebugMarksParsedAndUnhandled(t *testing.T) {
	cfg.SetForTest(t, func(c *cfg.Config) { c.Daemon.Debug = true })
	var buf bytes.Buffer
	md := NewMD(nil, nil, log.New(&buf, "", 0))
	bye := frame.PutU16(nil, MsgByeByeResponse)
	if err := md.handle(0, 0, bye); err != nil {
		t.Fatal(err)
	}
	unknown := append(frame.PutU16(nil, 0x00fe), 0x01)
	if err := md.handle(4, frame.FlagEncrypted, unknown); err != nil {
		t.Fatal(err)
	}
	s := buf.String()
	if !strings.Contains(s, "rx parsed") || !strings.Contains(s, "not-decrypted") || !strings.Contains(s, "byebye response") {
		t.Fatalf("parsed:\n%s", s)
	}
	if !strings.Contains(s, "rx unhandled ch=4") {
		t.Fatalf("unhandled:\n%s", s)
	}
	if strings.Contains(strings.Split(s, "rx unhandled")[1], "not-decrypted") {
		t.Fatalf("encrypted unhandled marked clear:\n%s", s)
	}
}

func TestDebugCryptoFailLogsSSLOnly(t *testing.T) {
	cfg.SetForTest(t, func(c *cfg.Config) { c.Daemon.Debug = true })
	var buf bytes.Buffer
	md := NewMD(nil, nil, log.New(&buf, "", 0))
	md.debugCryptoFail("decrypt", 1, frame.FlagEncrypted, 4, []byte{1, 2, 3, 4, 5}, errors.New("ssl: SSL_read failed (1)"))
	if !strings.Contains(buf.String(), "decrypt failed ch=1") {
		t.Fatal(buf.String())
	}
	buf.Reset()
	md.debugCryptoFail("encrypt", 1, frame.FlagEncrypted, 2, []byte{9, 9}, errors.New("write stall"))
	if buf.Len() != 0 {
		t.Fatalf("non-ssl error logged: %s", buf.String())
	}
}

func TestFormatInputCaptureTouchAndProto(t *testing.T) {
	// TouchEvent field 3: location field 1 x=10 y=20, action field 3 = 0
	loc := encodeLenKV(1, append(encodeProtoVarint(1, 10), encodeProtoVarint(2, 20)...))
	te := append(loc, encodeProtoVarint(3, 0)...)
	body := encodeLenKV(3, te)
	got := formatInputCapture(body)
	if !strings.Contains(got, "touch=10,20") {
		t.Fatalf("%q", got)
	}
	btn := encodeLenKV(5, []byte{0x08, 0x57, 0x10, 0x01})
	got = formatInputCapture(btn)
	if !strings.Contains(got, "proto=") {
		t.Fatalf("want proto walk, got %q", got)
	}
}
