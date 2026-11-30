package gps

import (
	"math"
	"strings"
	"testing"
	"time"
)

func TestNormalizeGPS(t *testing.T) {
	if Normalize("") != "geoclue" || Normalize("nope") != "geoclue" || Normalize("GeoClue") != "geoclue" {
		t.Fatal(Normalize(""))
	}
	if Normalize("mock") != "mock" || Normalize("Mock") != "mock" {
		t.Fatal(Normalize("Mock"))
	}
	mock := Open("mock").Snapshot()
	if mock.Kmh != 42 || !mock.HasSpeed || mock.HasPos || mock.HasCourse {
		t.Fatalf("mock %+v", mock)
	}
}

func TestPositionFromSample(t *testing.T) {
	p, ok := positionFrom(7, 1793143466, 10.123456789, -20.987654321, 100, geoAcc{Level: 6, Horiz: 17.4, Vert: 24.3})
	if !ok || math.Abs(p.lat-10.123456789) > 1e-5 || math.Abs(p.lon-(-20.987654321)) > 1e-5 {
		t.Fatalf("%+v %v", p, ok)
	}
	if !p.hasAlt || math.Abs(p.alt-100) > 0.1 || math.Abs(p.accH-17.4) > 0.1 {
		t.Fatalf("%+v", p)
	}
	if p.at.Unix() != 1793143466 {
		t.Fatal(p.at)
	}

	// A network fix has no altitude. That used to fail the text parser.
	net, ok := positionFrom(3, 1796023804, 10.5, -20.25, math.NaN(), geoAcc{Level: 4, Horiz: 75, Vert: math.NaN()})
	if !ok || net.hasAlt || math.Abs(net.accH-75) > 0.1 || net.accLevel != 4 {
		t.Fatalf("%+v %v", net, ok)
	}
	if _, ok := positionFrom(0, 0, math.NaN(), math.NaN(), math.NaN(), geoAcc{Level: 6, Horiz: math.NaN()}); ok {
		t.Fatal("empty chip")
	}

	got := formatSats(satellitesFrom(12, 46,
		[]int32{27, 10, 23, 32, 18, 15, 84, 326, 307, 234, 214, 206},
		[]satInfo{
			{27, 78, 189, 24}, {10, 73, 116, 32}, {84, 28, 83, 39},
			{326, 37, 67, 34}, {307, 21, 70, 33}, {234, 53, 104, 34},
			{214, 47, 125, 29}, {206, 22, 38, 29}, {8, 38, 90, 0},
		}))
	for _, name := range []string{"G27(el78 az189 snr24)", "R20(el28 az83 snr39)", "E26(el37 az67 snr34)", "E7(el21 az70 snr33)", "C34(el53 az104 snr34)", "C6(el22 az38 snr29)"} {
		if !strings.Contains(got, name) {
			t.Fatalf("missing %s in %s", name, got)
		}
	}
	if strings.Contains(got, "G8") {
		t.Fatalf("unused bird logged: %s", got)
	}
	if !strings.HasPrefix(got, "sats 12/46 ") {
		t.Fatal(got)
	}
}

type stubCall struct {
	fn func(dest, path, method string, out ...any) error
}

func (s stubCall) Call(dest, path, method string, out ...any) error {
	return s.fn(dest, path, method, out...)
}

func putPos(out []any, fields, ts int32, lat, lon, alt float64, acc geoAcc) {
	*out[0].(*int32) = fields
	*out[1].(*int32) = ts
	*out[2].(*float64) = lat
	*out[3].(*float64) = lon
	*out[4].(*float64) = alt
	*out[5].(*geoAcc) = acc
}

func TestSpeedFromDelta(t *testing.T) {
	n := 0
	s := &geoclueSource{calls: stubCall{fn: func(dest, path, method string, out ...any) error {
		if !strings.Contains(method, "GetPosition") {
			return fmtError("no sats")
		}
		n++
		acc := geoAcc{Level: 6, Horiz: 5, Vert: 8}
		if n == 1 {
			putPos(out, 7, 1000, 50, 19, 10, acc)
			return nil
		}
		// 0.0001° north is about 11.1 m, so one second is ~40 km/h.
		putPos(out, 7, 1001, 50.0001, 19, 10, acc)
		return nil
	}}}
	s.poll()
	first := s.Snapshot()
	if first.HasSpeed || first.HasCourse || !first.HasPos {
		t.Fatalf("first %+v", first)
	}
	if math.Abs(first.Lat-50) > 1e-6 || math.Abs(first.Lon-19) > 1e-6 || math.Abs(first.AccM-5) > 0.1 {
		t.Fatalf("first pos %+v", first)
	}
	s.poll()
	f := s.Snapshot()
	course := f.Course
	if course > 180 {
		course -= 360
	}
	if course < 0 {
		course = -course
	}
	if !f.HasSpeed || f.Kmh < 38 || f.Kmh > 42 || !f.HasCourse || course > 2 {
		t.Fatalf("%+v", f)
	}
	s.poll()
	s.poll()
	// Same second fix repeated: the stub stays on the second point, so the
	// third call is n==3 which still returns the 1001 point. dt is 0.
	// Force a no-fix and check the card drops.
	s.calls = stubCall{fn: func(dest, path, method string, out ...any) error {
		if strings.Contains(method, "GetPosition") {
			putPos(out, 0, 0, 0, 0, 0, geoAcc{})
		}
		return nil
	}}
	s.poll()
	lost := s.Snapshot()
	if lost.HasSpeed || lost.HasPos || lost.HasCourse || lost.Err == "" {
		t.Fatalf("lost fix %+v", lost)
	}
}

func TestSatNotesBaselineThenLockAndLoss(t *testing.T) {
	s := &geoclueSource{}
	base := satFix{used: 1, visible: 2, birds: []bird{
		{prn: 27, el: 78, az: 189, snr: 24, used: true},
		{prn: 8, el: 10, az: 20, snr: 0},
	}}
	if notes := s.notesFor(base, time.Unix(1000, 0)); notes != nil {
		t.Fatalf("baseline %+v", notes)
	}
	next := satFix{used: 2, visible: 2, birds: []bird{
		{prn: 27, el: 78, az: 189, snr: 24, used: true},
		{prn: 326, el: 37, az: 67, snr: 34, used: true},
	}}
	notes := s.notesFor(next, time.Unix(1001, 0))
	if len(notes) != 1 || !notes[0].Gain || notes[0].Title != "E26" {
		t.Fatalf("%+v", notes)
	}
	if notes[0].Kicker != "SAT LOCK  2/2" || notes[0].Sub != "Galileo | European Union" || notes[0].Detail != "EL 37    AZ 67    SNR 34" || notes[0].Flag != "eu" {
		t.Fatalf("%+v", notes[0])
	}
	lost := satFix{used: 1, visible: 1, birds: []bird{
		{prn: 326, el: 37, az: 67, snr: 34, used: true},
	}}
	notes = s.notesFor(lost, time.Unix(1002, 0))
	if len(notes) != 1 || notes[0].Gain || notes[0].Title != "G27" || notes[0].Kicker != "SAT LOST  1/1" || notes[0].Sub != "GPS | United States" || notes[0].Flag != "us" {
		t.Fatalf("%+v", notes)
	}
	// Bring G27 back, then drop it again inside the loss quiet window.
	_ = s.notesFor(base, time.Unix(1003, 0))
	notes = s.notesFor(lost, time.Unix(1004, 0))
	if len(notes) != 0 {
		t.Fatalf("repeat %+v", notes)
	}
}

func TestSatBurstKeepsEachBird(t *testing.T) {
	s := &geoclueSource{}
	_ = s.notesFor(satFix{birds: []bird{{prn: 1, used: true}}}, time.Unix(1, 0))
	var birds []bird
	for _, prn := range []int{1, 10, 84, 234} {
		birds = append(birds, bird{prn: prn, el: 10, az: 20, snr: 15, used: true})
	}
	notes := s.notesFor(satFix{used: 4, birds: birds}, time.Unix(2, 0))
	if len(notes) != 3 || notes[0].Title != "G10" || notes[1].Flag != "ru" || notes[2].Flag != "cn" {
		t.Fatalf("%+v", notes)
	}
}

func TestSatQuietLastsFiveMinutes(t *testing.T) {
	s := &geoclueSource{}
	t0 := time.Unix(0, 0)
	only := satFix{birds: []bird{{prn: 27, used: true}}}
	both := satFix{birds: []bird{
		{prn: 27, used: true},
		{prn: 326, el: 37, az: 67, snr: 34, used: true},
	}}
	if s.notesFor(only, t0) != nil {
		t.Fatal("baseline")
	}
	if notes := s.notesFor(both, t0.Add(time.Second)); len(notes) != 1 || !notes[0].Gain {
		t.Fatalf("first %+v", notes)
	}
	_ = s.notesFor(only, t0.Add(2*time.Second))
	if notes := s.notesFor(both, t0.Add(3*time.Minute)); len(notes) != 0 {
		t.Fatalf("inside window %+v", notes)
	}
	_ = s.notesFor(only, t0.Add(3*time.Minute+time.Second))
	notes := s.notesFor(both, t0.Add(6*time.Minute))
	if len(notes) != 1 || !notes[0].Gain || notes[0].Title != "E26" {
		t.Fatalf("after window %+v", notes)
	}
}

func TestGNSSGate(t *testing.T) {
	p := point{ok: true, lat: 50.2, lon: 19.0, accH: 17, accLevel: 6}
	net := point{ok: true, accH: 240, accLevel: 3}
	if !gnssFix(p) || gnssFix(net) {
		t.Fatal("accuracy gate")
	}
	note := SatNote{Gain: true, Title: "E26", Sub: "Galileo - European Union"}
	if note.Flash() != "LOCK E26 Galileo" {
		t.Fatal(note.Flash())
	}
}

func TestStationaryJitterIsZero(t *testing.T) {
	t0 := time.Unix(1000, 0)
	parked := []point{
		{at: t0, lat: 50, lon: 19, accH: 17, ok: true},
		{at: t0.Add(time.Second), lat: 50.00012, lon: 19, accH: 17, ok: true},
	}
	kmh, _, ok := speedFromTrack(parked)
	if !ok || kmh != 0 {
		t.Fatalf("inside accuracy %d %v", kmh, ok)
	}
	// 14m out and back is a one-sample spike, not motion.
	out := []point{
		{at: t0, lat: 50, lon: 19, accH: 5, ok: true},
		{at: t0.Add(time.Second), lat: 50.00013, lon: 19, accH: 5, ok: true},
		{at: t0.Add(2 * time.Second), lat: 50, lon: 19, accH: 5, ok: true},
	}
	kmh, _, ok = speedFromTrack(out)
	if !ok || kmh != 0 {
		t.Fatalf("there and back %d %v", kmh, ok)
	}
}

func TestHaversineNorth(t *testing.T) {
	a := point{lat: 50, lon: 19, at: time.Unix(1000, 0)}
	b := point{lat: 50.0001, lon: 19, at: time.Unix(1001, 0)}
	kmh, ok := speedKmh(a, b, time.Second)
	if !ok || kmh < 38 || kmh > 42 {
		t.Fatalf("%d %v", kmh, ok)
	}
}
