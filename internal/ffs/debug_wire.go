package ffs

import (
	"fmt"
	"log"
	"time"

	"github.com/cargadgetd/cargadgetd/internal/cfg"
	"github.com/cargadgetd/cargadgetd/internal/debuglog"
)

var usbDbg debuglog.Table

func debugBulk(dir string, ch, flags uint8, n int, dur time.Duration) {
	if !cfg.Get().Daemon.Debug {
		return
	}
	hit := usbDbg.Next(fmt.Sprintf("%s/%d", dir, ch), time.Now())
	if !hit.Emit {
		return
	}
	switch {
	case hit.Announce:
		log.Printf("usb %s ch=%d flags=%#x n=%d dur=%s (further packets ignored)",
			dir, ch, flags, n, dur.Round(time.Microsecond))
	case hit.Sampled:
		log.Printf("usb %s ch=%d flags=%#x n=%d dur=%s skipped=%d in %s",
			dir, ch, flags, n, dur.Round(time.Microsecond), hit.Skipped, hit.Elapsed.Round(time.Millisecond))
	default:
		log.Printf("usb %s ch=%d flags=%#x n=%d dur=%s",
			dir, ch, flags, n, dur.Round(time.Microsecond))
	}
}

func debugEp0(name string, setup []byte) {
	if !cfg.Get().Daemon.Debug {
		return
	}
	hit := usbDbg.Next("ep0", time.Now())
	if !hit.Emit {
		return
	}
	switch {
	case hit.Announce:
		log.Printf("usb ep0 %s setup=%x (further packets ignored)", name, setup)
	case hit.Sampled:
		log.Printf("usb ep0 %s skipped=%d in %s", name, hit.Skipped, hit.Elapsed.Round(time.Millisecond))
	default:
		log.Printf("usb ep0 %s setup=%x", name, setup)
	}
}
