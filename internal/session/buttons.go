package session

import (
	"google.golang.org/protobuf/proto"

	"github.com/cargadgetd/cargadgetd/internal/aapb"
)

// Button is a parsed InputEvent key (ButtonsEvent).
type Button struct {
	ScanCode int
	Pressed  bool
}

// ParseButtons extracts ButtonEvents from an InputEvent payload.
// Accepts ButtonsEvent as field 4 (aasdk) or field 5 (aa.proto). Field 3 is
// TouchEvent and is skipped. Inner field 2 > 1 is treated as a touch Y, not
// is_pressed, so TouchLocation blobs are not mistaken for keys.
func ParseButtons(msg []byte) []Button {
	body := msg
	if len(msg) >= 2 && msg[0] == 0x80 && msg[1] == 0x01 {
		body = msg[2:]
	}
	var rep aapb.InputReport
	if proto.Unmarshal(body, &rep) != nil {
		return nil
	}
	var out []Button
	out = append(out, buttonsFrom(rep.GetKeyEventBatch())...)
	out = append(out, buttonsFrom(rep.GetLegacyKeyEventBatch())...)
	return out
}

func buttonsFrom(batch *aapb.KeyEventBatch) []Button {
	if batch == nil {
		return nil
	}
	var out []Button
	for _, ev := range batch.GetKeyEvents() {
		if btn, ok := buttonFrom(ev); ok {
			out = append(out, btn)
		}
	}
	return out
}

func buttonFrom(ev *aapb.KeyEvent) (Button, bool) {
	if ev == nil || ev.GetKeycode() == 0 {
		return Button{}, false
	}
	if ev.Down != nil && *ev.Down > 1 {
		return Button{}, false
	}
	pressed := ev.Down == nil || *ev.Down != 0
	return Button{ScanCode: int(ev.GetKeycode()), Pressed: pressed}, true
}

// Knob is one detent of a relative input (LIVI RelativeEvent).
type Knob struct {
	Code  int
	Delta int
}

// ParseKnobs reads RelativeEventBatch (InputReport field 6). A multi-detent
// delta becomes that many ±1 steps, capped so a corrupt value cannot flood
// the UI thread.
func ParseKnobs(msg []byte) []Knob {
	body := msg
	if len(msg) >= 2 && msg[0] == 0x80 && msg[1] == 0x01 {
		body = msg[2:]
	}
	var rep aapb.InputReport
	if proto.Unmarshal(body, &rep) != nil || rep.GetRelativeEventBatch() == nil {
		return nil
	}
	var out []Knob
	for _, ev := range rep.GetRelativeEventBatch().GetRelativeEvents() {
		code := int(ev.GetKeycode())
		if code == 0 || ev.Delta == nil || ev.GetDelta() == 0 {
			continue
		}
		delta := int(ev.GetDelta())
		n := delta
		if n < 0 {
			n = -n
		}
		if n > 8 {
			n = 8
		}
		step := 1
		if delta < 0 {
			step = -1
		}
		for i := 0; i < n; i++ {
			out = append(out, Knob{Code: code, Delta: step})
		}
	}
	return out
}
