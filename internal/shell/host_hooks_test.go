package shell

import "testing"

func TestHostHooksReachHandlers(t *testing.T) {
	var gotID string
	var gotKind int
	var gotActive, gotCar int
	SetAttentionHandler(func(id string, kind int) {
		gotID, gotKind = id, kind
	})
	SetCallAudioHandler(func(active, useCar int) {
		gotActive, gotCar = active, useCar
	})
	SetCarAudioOK(func() int { return 1 })
	t.Cleanup(func() {
		SetAttentionHandler(nil)
		SetCallAudioHandler(nil)
		SetCarAudioOK(nil)
	})

	dispatchAttention("phone", 0)
	dispatchCallAudio(1, 1)
	if gotID != "phone" || gotKind != 0 {
		t.Fatalf("attention %s %d", gotID, gotKind)
	}
	if gotActive != 1 || gotCar != 1 {
		t.Fatalf("call audio %d %d", gotActive, gotCar)
	}
	if dispatchCarAudioOK() != 1 {
		t.Fatal("car audio ok")
	}
	dispatchAttention("nope", 1)
	if gotID != "nope" || gotKind != 1 {
		t.Fatalf("second attention %s %d", gotID, gotKind)
	}
}
