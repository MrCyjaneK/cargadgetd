package session

import "testing"

func TestHandshakeButtonsAcceptsEverything(t *testing.T) {
	got := handshakeButtons(nil)
	for _, h := range huInputs {
		if !containsInt(got, h.Code) {
			t.Fatalf("missing %d %s in %v", h.Code, h.Name, got)
		}
	}
	for _, c := range []int{5, 6, 85, 87, 88, 126, 127} {
		if !containsInt(got, c) {
			t.Fatalf("missing media/call %d in %v", c, got)
		}
	}
}

func TestHandshakeButtonsUsesHUListOnly(t *testing.T) {
	got := handshakeButtons([]int{3, 4, 85, 87, 88, 66})
	for _, c := range []int{3, 4, 66, 85, 87, 88} {
		if !containsInt(got, c) {
			t.Fatalf("missing advertised %d in %v", c, got)
		}
	}
	for _, c := range []int{5, 6, 86, 200} {
		if containsInt(got, c) {
			t.Fatalf("bound unadvertised %d in %v", c, got)
		}
	}
}

func TestBindingRejectionIsKeycodeNotBound(t *testing.T) {
	body := []byte{0x08, 0xee, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x01}
	st, ok := protoVarintField(body, 1)
	if !ok || int32(st) != -18 {
		t.Fatalf("status %d ok=%v", int32(st), ok)
	}
	if messageStatusName(-18) != "KEYCODE_NOT_BOUND" {
		t.Fatalf("name %s", messageStatusName(-18))
	}
}

func TestHandshakeBodyIsPacked(t *testing.T) {
	body := handshakeBody([]int{85, 87, 65536})
	if len(body) < 2 || body[0] != 0x0a {
		t.Fatalf("want one packed field 1, got %x", body)
	}
	got := parsePackedVarints(body[2:])
	if len(got) != 3 || got[0] != 85 || got[1] != 87 || got[2] != 65536 {
		t.Fatalf("%v from %x", got, body)
	}
}

func TestHuInputName(t *testing.T) {
	n, ok := HuInputName(87)
	if !ok || n != "next" {
		t.Fatalf("87 → %q %v", n, ok)
	}
	n, ok = HuInputName(85)
	if !ok || n != "playpause" {
		t.Fatalf("85 → %q %v", n, ok)
	}
	n, ok = HuInputName(127)
	if !ok || n != "pause" {
		t.Fatalf("127 → %q %v", n, ok)
	}
	if _, ok := HuInputName(99); ok {
		t.Fatal("99 should be unknown")
	}
	if n, ok := HuInputName(82); !ok || n != "menu" {
		t.Fatalf("android menu %q %v", n, ok)
	}
	if n, ok := HuInputName(126); !ok || n != "play" {
		t.Fatalf("play %q %v", n, ok)
	}
	if n, ok := HuInputName(66); !ok || n != "enter" {
		t.Fatalf("enter %q %v", n, ok)
	}
	if n, ok := HuInputName(5); !ok || n != "call" {
		t.Fatalf("call %q %v", n, ok)
	}
	if n, ok := HuInputName(6); !ok || n != "endcall" {
		t.Fatalf("endcall %q %v", n, ok)
	}
}

func containsInt(s []int, v int) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}
