package session

import (
	"fmt"
	"strings"
	"time"

	"google.golang.org/protobuf/encoding/prototext"
	"google.golang.org/protobuf/proto"

	"github.com/cargadgetd/cargadgetd/internal/aapb"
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
	inner := inputProtoText(body)
	if t, ok := ParseTouch(body); ok {
		if inner != "" {
			return fmt.Sprintf("touch=%d,%d action=%d proto=%s", t.X, t.Y, t.Action, inner)
		}
		return fmt.Sprintf("touch=%d,%d action=%d", t.X, t.Y, t.Action)
	}
	if inner == "" {
		if len(body) == 0 {
			return "(empty)"
		}
		return fmt.Sprintf("proto=%x", body)
	}
	return "proto=" + inner
}

func inputProtoText(body []byte) string {
	var rep aapb.InputReport
	if proto.Unmarshal(body, &rep) != nil {
		return ""
	}
	return strings.TrimSpace(prototext.Format(&rep))
}
