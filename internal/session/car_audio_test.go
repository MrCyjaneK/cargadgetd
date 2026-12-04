package session

import (
	"bytes"
	"encoding/hex"
	"io"
	"log"
	"testing"
)

type fakeHF struct {
	addr                  string
	bonded                bool
	connected             bool
	connects, disconnects int
}

func (f *fakeHF) SetAddress(addr string) { f.addr = addr }
func (f *fakeHF) Address() string        { return f.addr }
func (f *fakeHF) Available() bool        { return f.addr != "" && f.bonded }
func (f *fakeHF) Connect() error {
	f.connects++
	f.connected = true
	return nil
}
func (f *fakeHF) Disconnect() error {
	f.disconnects++
	f.connected = false
	return nil
}

func testMD() *MD {
	return &MD{log: log.New(io.Discard, "", 0)}
}

func TestSubaruDiscoverySelectsHandsfreeNotGuidance(t *testing.T) {
	raw, err := hex.DecodeString("0a0f08012a0b0801120708807d101018010a1108021a0d080110011a0708807d101018010a1208031a0e080110031a080880f702101018020a1b080432170a1141303a35363a42323a45433a41423a3746120202030a2b080522270a1b030413141516174252545557587e7f808004818004828004848004120808a00610e00318010a0408064a000a120807120e0a0208030a02080a0a02080d10000a4008081a3c080322120803100218e00820d80428a001300040904e22120802100218e00320f00128a001300040904e2210080110021800200028a001300040904e12065375626172751a065355424152552204323031372a104130353642324543414237464133373530003a064841524d414e420a5375626172755f4d69644a0831372e35322e3231520f52656c5f55302e31382e34332e32306800")
	if err != nil {
		t.Fatal(err)
	}
	ch, err := hex.DecodeString("080432170a1141303a35363a42323a45433a41423a374612020203")
	if err != nil {
		t.Fatal(err)
	}
	if got := parseCarAddress(ch); got != "A0:56:B2:EC:AB:7F" {
		t.Fatalf("address %q", got)
	}
	hf := &fakeHF{bonded: true}
	m := testMD()
	m.UseHandsfree(hf)
	var proj bytes.Buffer
	m.rw = &proj
	m.parseSDR(raw)
	if m.carAddr != "A0:56:B2:EC:AB:7F" || hf.addr != m.carAddr {
		t.Fatalf("car %q link %q", m.carAddr, hf.addr)
	}
	if m.audioType != AudioTypeMedia {
		t.Fatalf("call speaker picked %s", audioTypeName(m.audioType))
	}
	if m.AudioCh != 3 {
		t.Fatalf("audio channel %d", m.AudioCh)
	}
	if m.CarAudioOK() != 1 {
		t.Fatal("bonded car should be available")
	}
	for _, usb := range []bool{true, false} {
		m.usbBulk = usb
		before := proj.Len()
		m.CallAudio(1, 1)
		if !hf.connected {
			t.Fatal("handsfree not connected")
		}
		if proj.Len() != before {
			t.Fatal("call audio wrote the projection")
		}
		m.CallAudio(0, 0)
		if hf.connected {
			t.Fatal("handsfree still connected")
		}
		if proj.Len() != before {
			t.Fatal("disconnect wrote the projection")
		}
	}
	if hf.connects != 2 || hf.disconnects != 2 {
		t.Fatalf("connects=%d disconnects=%d", hf.connects, hf.disconnects)
	}
}

func TestDesktopDiscoveryHasNoCarAddress(t *testing.T) {
	// Guidance on 4 and media on 5, the desktop head unit shape, with no
	// Bluetooth service.
	raw, err := hex.DecodeString("0a1108041a0d080110011a0708807d101018010a1208051a0e080110031a080880f70210101802")
	if err != nil {
		t.Fatal(err)
	}
	hf := &fakeHF{bonded: true}
	m := testMD()
	m.UseHandsfree(hf)
	m.parseSDR(raw)
	if m.carAddr != "" || m.CarAudioOK() != 0 {
		t.Fatalf("addr %q ok %d", m.carAddr, m.CarAudioOK())
	}
	if m.audioType != AudioTypeMedia {
		t.Fatalf("speaker %s", audioTypeName(m.audioType))
	}
}

func TestUnbondedCarIsRejected(t *testing.T) {
	m := testMD()
	hf := &fakeHF{}
	m.UseHandsfree(hf)
	m.carAddr = "A0:56:B2:EC:AB:7F"
	hf.SetAddress(m.carAddr)
	if m.CarAudioOK() != 0 {
		t.Fatal("unbonded car accepted")
	}
	hf.bonded = true
	if m.CarAudioOK() != 1 {
		t.Fatal("bonded car rejected")
	}
}
