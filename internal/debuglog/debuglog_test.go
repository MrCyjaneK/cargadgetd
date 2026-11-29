package debuglog

import (
	"testing"
	"time"
)

func TestAllowBoundaries(t *testing.T) {
	for n := uint64(1); n <= 500; n++ {
		if !Allow(n) {
			t.Fatalf("packet %d must log", n)
		}
	}
	if Allow(501) {
		t.Fatal("501 must be skipped")
	}
	if !Allow(1000) || Allow(1001) {
		t.Fatal("1000/1001")
	}
	if !Allow(10_000) || Allow(10_001) {
		t.Fatal("10000/10001")
	}
	if !Allow(20_000) || Allow(15_000) {
		t.Fatal("20000/15000")
	}
	if !Allow(100_000) || Allow(100_001) {
		t.Fatal("100000/100001")
	}
	if !Allow(200_000) || Allow(150_000) {
		t.Fatal("200000/150000")
	}
}

func TestHitAnnounceAndSkip(t *testing.T) {
	var tab Table
	t0 := time.Unix(1_000, 0)
	var hit500 Hit
	for n := 1; n <= 500; n++ {
		hit500 = tab.Next("k", t0)
		if !hit500.Emit {
			t.Fatalf("packet %d dropped", n)
		}
	}
	if !hit500.Announce || hit500.Sampled || hit500.Skipped != 0 {
		t.Fatalf("500th: %+v", hit500)
	}
	for n := 501; n < 1000; n++ {
		if hit := tab.Next("k", t0); hit.Emit {
			t.Fatalf("packet %d logged", n)
		}
	}
	hit := tab.Next("k", t0.Add(16400*time.Millisecond))
	if !hit.Emit || !hit.Sampled || hit.Announce {
		t.Fatalf("1000th flags: %+v", hit)
	}
	if hit.Skipped != 499 {
		t.Fatalf("skipped=%d", hit.Skipped)
	}
	if hit.Elapsed != 16400*time.Millisecond {
		t.Fatalf("elapsed=%s", hit.Elapsed)
	}
}
