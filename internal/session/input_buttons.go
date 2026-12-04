package session

import (
	"sort"

	"github.com/cargadgetd/cargadgetd/internal/aapb"
)

// huInput is a named GAL key dispatched to plugins as
//
//	void cargadgetd_app_<id>_huinput_<Name>(int pressed); // 1 down, 0 up

var huInputs = []struct {
	Code int
	Name string
}{
	{1, "mic"},
	{2, "menu"},
	{3, "home"},
	{4, "back"},
	{5, "call"},
	{6, "endcall"},
	{7, "key0"},
	{8, "key1"},
	{9, "key2"},
	{10, "key3"},
	{11, "key4"},
	{12, "key5"},
	{13, "key6"},
	{14, "key7"},
	{15, "key8"},
	{16, "key9"},
	{17, "star"},
	{18, "pound"},
	{19, "dpad_up"},
	{20, "dpad_down"},
	{21, "dpad_left"},
	{22, "dpad_right"},
	{23, "dpad_click"},
	{24, "volume_up"},
	{25, "volume_down"},
	{66, "enter"},
	{79, "headsethook"},
	{81, "plus"},
	{82, "menu"},
	{84, "search"},
	{85, "playpause"},
	{86, "stop"},
	{87, "next"},
	{88, "prev"},
	{89, "rewind"},
	{90, "fast_forward"},
	{91, "mute"},
	{126, "play"},
	{127, "pause"},
	{164, "volume_mute"},
	{219, "assist"},
	{231, "voice_assist"},
	{260, "navigate_previous"},
	{261, "navigate_next"},
	{262, "navigate_in"},
	{263, "navigate_out"},
	{268, "dpad_up_left"},
	{269, "dpad_down_left"},
	{270, "dpad_up_right"},
	{271, "dpad_down_right"},
	{65536, "rotary"},
	{65537, "media"},
	{65538, "navigation"},
	{65539, "radio"},
	{65540, "tel"},
}

func huInputCodes() []int {
	out := make([]int, len(huInputs))
	for i, h := range huInputs {
		out[i] = h.Code
	}
	return out
}

// HuInputName is the plugin ABI suffix for a GAL scan_code.
func HuInputName(code int) (string, bool) {
	for _, h := range huInputs {
		if h.Code == code {
			return h.Name, true
		}
	}
	return "", false
}

func handshakeButtons(hu []int) []int {
	seen := make(map[int]bool, len(hu))
	var out []int
	add := func(c int) {
		if c <= 0 || seen[c] {
			return
		}
		seen[c] = true
		out = append(out, c)
	}
	if len(hu) == 0 {
		for _, c := range huInputCodes() {
			add(c)
		}
	} else {
		for _, c := range hu {
			add(c)
		}
	}
	sort.Ints(out)
	return out
}

// handshakeBody is KeyBindingRequest.keycodes, packed the way the protocol
// declares repeated int32 keycodes.
func handshakeBody(codes []int) []byte {
	msg := &aapb.KeyBindingRequest{}
	for _, c := range codes {
		if c <= 0 {
			continue
		}
		msg.Keycodes = append(msg.Keycodes, int32(c))
	}
	return marshalProto(msg)
}

// KnobEvent is the plugin name for one detent of a relative key (LIVI sends
// the scroll wheel as RotaryController plus a signed delta, not a press).
func KnobEvent(code, delta int) (string, bool) {
	name, ok := HuInputName(code)
	if !ok || delta == 0 {
		return "", false
	}
	if delta > 0 {
		return name + "_cw", true
	}
	return name + "_ccw", true
}
