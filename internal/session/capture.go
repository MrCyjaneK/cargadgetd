package session

import (
	"fmt"
	"time"
)

func (m *MD) capturef(kind, format string, args ...any) {
	if m == nil || m.log == nil || !debugOn() {
		return
	}
	msg := fmt.Sprintf(format, args...)
	hit := m.dbg.Next("capture/"+kind, time.Now())
	if !hit.Emit {
		return
	}
	switch {
	case hit.Announce:
		m.log.Printf("capture %s %s (further packets ignored)", kind, msg)
	case hit.Sampled:
		m.log.Printf("capture %s skipped=%d in %s", kind, hit.Skipped, hit.Elapsed.Round(time.Millisecond))
	default:
		m.log.Printf("capture %s %s", kind, msg)
	}
}

func formatInputCapture(body []byte) string {
	inner := formatProtoInner(body)
	if t, ok := ParseTouch(body); ok {
		if inner != "" {
			return fmt.Sprintf("touch=%d,%d action=%d proto=%s", t.X, t.Y, t.Action, inner)
		}
		return fmt.Sprintf("touch=%d,%d action=%d", t.X, t.Y, t.Action)
	}
	if inner == "" {
		return "(empty)"
	}
	return "proto=" + inner
}
