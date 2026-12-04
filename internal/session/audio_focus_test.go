package session

import (
	"io"
	"log"
	"testing"
)

func TestAudioFocusGrantStates(t *testing.T) {
	cases := []struct {
		name  string
		body  []byte
		grant bool
	}{
		{name: "gain", body: []byte{0x08, 0x01, 0x10, 0x00}, grant: true},
		{name: "gain transient", body: []byte{0x08, 0x02}, grant: true},
		{name: "loss", body: []byte{0x08, 0x03, 0x10, 0x01}, grant: false},
		{name: "duck", body: []byte{0x08, 0x04}, grant: true},
		{name: "loss transient", body: []byte{0x08, 0x05}, grant: false},
		{name: "gain media", body: []byte{0x08, 0x06}, grant: true},
		{name: "gain guidance", body: []byte{0x08, 0x07}, grant: true},
		{name: "invalid", body: []byte{0x08, 0x00}, grant: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := NewMD(nil, nil, log.New(io.Discard, "", 0))
			payload := append([]byte{0x00, 0x13}, tc.body...)
			if err := m.handle(0, 0, payload); err != nil {
				t.Fatal(err)
			}
			if m.AudioFocusGranted() != tc.grant {
				t.Fatalf("granted=%v want %v", m.AudioFocusGranted(), tc.grant)
			}
			if msg, ok := tryAudio(m); ok {
				t.Fatalf("focus before StartInd enqueued %x", msg.payload)
			}
		})
	}
}

func TestAudioFocusLossThenGainRestartsPCM(t *testing.T) {
	m := NewMD(nil, nil, log.New(io.Discard, "", 0))
	// First gain only releases OpenAudio. It must not send StartInd itself.
	if err := m.handle(0, 0, []byte{0x00, 0x13, 0x08, 0x01, 0x10, 0x00}); err != nil {
		t.Fatal(err)
	}
	if !m.AudioFocusGranted() {
		t.Fatal("GAIN should grant")
	}
	select {
	case <-m.audioFocusOK:
	default:
		t.Fatal("first gain should release OpenAudio")
	}
	if msg, ok := tryAudio(m); ok {
		t.Fatalf("first gain enqueued %x", msg.payload)
	}

	m.audioStarted.Store(true)
	// Fiat body 08031001 is LOSS plus unsolicited=1. Non-zero used to count as a grant.
	if err := m.handle(0, 0, []byte{0x00, 0x13, 0x08, 0x03, 0x10, 0x01}); err != nil {
		t.Fatal(err)
	}
	if m.AudioFocusGranted() {
		t.Fatal("LOSS should stop PCM")
	}

	if err := m.handle(0, 0, []byte{0x00, 0x13, 0x08, 0x01, 0x10, 0x00}); err != nil {
		t.Fatal(err)
	}
	if !m.AudioFocusGranted() {
		t.Fatal("GAIN after LOSS should grant")
	}
	msg, ok := tryAudio(m)
	if !ok || len(msg.payload) < 2 || msg.payload[0] != 0x80 || msg.payload[1] != 0x01 {
		t.Fatalf("regain StartInd = %v %x", ok, msg.payload)
	}
}

func TestAudioFocusDuckKeepsPCM(t *testing.T) {
	m := NewMD(nil, nil, log.New(io.Discard, "", 0))
	m.audioStarted.Store(true)
	m.audioFocusGrant.Store(true)
	if err := m.handle(0, 0, []byte{0x00, 0x13, 0x08, 0x04}); err != nil {
		t.Fatal(err)
	}
	if !m.AudioFocusGranted() {
		t.Fatal("LOSS_TRANSIENT_CAN_DUCK should keep PCM")
	}
	if msg, ok := tryAudio(m); ok {
		t.Fatalf("duck while granted enqueued %x", msg.payload)
	}
}

func tryAudio(m *MD) (outMsg, bool) {
	select {
	case msg := <-m.audioQ:
		return msg, true
	default:
		return outMsg{}, false
	}
}
