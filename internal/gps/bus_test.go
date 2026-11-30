package gps

import (
	"testing"
)

func TestStartHoldsProvidersAndStopReleases(t *testing.T) {
	h := &fakeHold{}
	prev := dialHold
	dialHold = func() refHold { return h }
	t.Cleanup(func() { dialHold = prev })
	s := &geoclueSource{}
	s.start()
	if !s.held || !s.net {
		t.Fatalf("held %v net %v", s.held, s.net)
	}
	if len(h.dests) != 2 || h.dests[0] != hybrisDest || h.dests[1] != mlsDest {
		t.Fatalf("%v", h.dests)
	}
	s.Close()
	if !h.released {
		t.Fatal("hold still open")
	}
}

type fakeHold struct {
	dests    []string
	released bool
}

func (f *fakeHold) Hold(dest, path string) error {
	f.dests = append(f.dests, dest)
	if path == "" {
		return fmtError("empty path")
	}
	return nil
}

func (f *fakeHold) Release() { f.released = true }

type fmtError string

func (e fmtError) Error() string { return string(e) }
