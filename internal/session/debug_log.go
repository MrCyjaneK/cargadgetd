package session

import (
	"encoding/binary"
	"strings"
	"time"

	"github.com/cargadgetd/cargadgetd/internal/cfg"
	"github.com/cargadgetd/cargadgetd/internal/debuglog"
	"github.com/cargadgetd/cargadgetd/internal/frame"
)

func debugOn() bool { return cfg.Get().Daemon.Debug }

func (m *MD) debugInbound(channel, flags uint8, msgType uint16, body []byte) {
	if !debugOn() {
		return
	}
	detail, _ := knownMessage(msgType, body)
	note := ""
	if flags&frame.FlagEncrypted == 0 {
		note = "not-decrypted"
	}
	m.debugMsg("rx", channel, flags, msgType, body, !m.rxUnhandled, detail, note)
}

func (m *MD) debugOutbound(msg outMsg) {
	if !debugOn() {
		return
	}
	mt := uint16(0)
	body := msg.payload
	if len(msg.payload) >= 2 {
		mt = binary.BigEndian.Uint16(msg.payload[:2])
		body = msg.payload[2:]
	}
	detail, _ := knownMessage(mt, body)
	note := ""
	if msg.flags&frame.FlagEncrypted == 0 {
		note = "not-decrypted"
	}
	m.debugMsg("tx", msg.channel, msg.flags, mt, body, true, detail, note)
}

// debugUSBPayload logs one decrypted (or still-clear) USB frame. The
// FunctionFS line records the URB size and duration; this line is the
// plaintext head. Decrypt is the session's real SSL_read, not a second one.
func (m *MD) debugUSBPayload(dir string, channel, flags uint8, plain []byte, decrypted bool) {
	if !debugOn() || !m.usbBulk {
		return
	}
	hit := m.dbg.Next(streamKey("usb/"+dir, channel, 0), time.Now())
	if !hit.Emit {
		return
	}
	note := ""
	if !decrypted {
		note = " not-decrypted"
	}
	switch {
	case hit.Announce:
		m.log.Printf("usb %s ch=%d flags=%#x len=%d head=%x%s (further packets ignored)",
			dir, channel, flags, len(plain), debuglog.Head(plain, debuglog.HeadN), note)
	case hit.Sampled:
		m.log.Printf("usb %s ch=%d flags=%#x len=%d%s skipped=%d in %s",
			dir, channel, flags, len(plain), note, hit.Skipped, hit.Elapsed.Round(time.Millisecond))
	default:
		m.log.Printf("usb %s ch=%d flags=%#x len=%d head=%x%s",
			dir, channel, flags, len(plain), debuglog.Head(plain, debuglog.HeadN), note)
	}
}

func (m *MD) debugVideoTX(au []byte) {
	if !debugOn() {
		return
	}
	hit := m.dbg.Next("video_tx", time.Now())
	if !hit.Emit {
		return
	}
	switch {
	case hit.Announce:
		m.log.Printf("video_tx au=%dB head=%x (further packets ignored)", len(au), debuglog.Head(au, debuglog.HeadN))
	case hit.Sampled:
		m.log.Printf("video_tx au=%dB skipped=%d in %s", len(au), hit.Skipped, hit.Elapsed.Round(time.Millisecond))
	default:
		m.log.Printf("video_tx au=%dB head=%x", len(au), debuglog.Head(au, debuglog.HeadN))
	}
}

func (m *MD) debugCryptoFail(op string, channel, flags uint8, n int, head []byte, err error) {
	if err == nil || !debugOn() || !strings.Contains(err.Error(), "ssl:") {
		return
	}
	m.log.Printf("%s failed ch=%d flags=%#x len=%d head=%x: %v",
		op, channel, flags, n, debuglog.Head(head, debuglog.FailHeadN), err)
}

func (m *MD) debugMsg(dir string, channel, flags uint8, msgType uint16, body []byte, parsed bool, detail, note string) {
	kind := "unhandled"
	if parsed {
		kind = "parsed"
	}
	key := dir + "/" + kind
	hit := m.dbg.Next(streamKey(key, channel, msgType), time.Now())
	if !hit.Emit {
		return
	}
	if detail != "" {
		detail = " " + detail
	}
	if note != "" {
		note = " " + note
	}
	switch {
	case hit.Announce:
		m.log.Printf("%s %s ch=%d flags=%#x msg=0x%04x%s len=%d head=%x%s (further packets ignored)",
			dir, kind, channel, flags, msgType, detail, len(body), debuglog.Head(body, debuglog.HeadN), note)
	case hit.Sampled:
		m.log.Printf("%s %s ch=%d flags=%#x msg=0x%04x%s len=%d%s skipped=%d in %s",
			dir, kind, channel, flags, msgType, detail, len(body), note, hit.Skipped, hit.Elapsed.Round(time.Millisecond))
	default:
		m.log.Printf("%s %s ch=%d flags=%#x msg=0x%04x%s len=%d head=%x%s",
			dir, kind, channel, flags, msgType, detail, len(body), debuglog.Head(body, debuglog.HeadN), note)
	}
}

func streamKey(prefix string, channel uint8, msgType uint16) string {
	var b [16]byte
	b[0] = channel
	b[1] = byte(msgType >> 8)
	b[2] = byte(msgType)
	return prefix + "/" + string(b[:3])
}
