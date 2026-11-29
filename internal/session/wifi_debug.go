package session

import (
	"fmt"
	"log"
	"net"
	"time"

	"github.com/cargadgetd/cargadgetd/internal/debuglog"
	"github.com/cargadgetd/cargadgetd/internal/frame"
)

var wifiDbg debuglog.Table

func WrapWifi(c net.Conn) net.Conn {
	if c == nil {
		return nil
	}
	return wifiConn{c}
}

type wifiConn struct {
	net.Conn
}

func (w wifiConn) Write(p []byte) (int, error) {
	start := time.Now()
	n, err := w.Conn.Write(p)
	if err != nil || n == 0 {
		return n, err
	}
	var ch, flags uint8
	if len(p) >= 2 {
		ch, flags = p[0], p[1]
	}
	debugWifiWire("tx", ch, flags, n, time.Since(start))
	return n, nil
}

func aaWireLen(f frame.Frame) int {
	n := 4 + len(f.Payload)
	if f.Flags&frame.FlagFirst != 0 && f.Flags&frame.FlagLast == 0 {
		n += 4
	}
	return n
}

func debugWifiWire(dir string, ch, flags uint8, n int, dur time.Duration) {
	if !debugOn() {
		return
	}
	hit := wifiDbg.Next(fmt.Sprintf("%s/%d", dir, ch), time.Now())
	if !hit.Emit {
		return
	}
	switch {
	case hit.Announce:
		log.Printf("wifi %s ch=%d flags=%#x n=%d dur=%s (further packets ignored)",
			dir, ch, flags, n, dur.Round(time.Microsecond))
	case hit.Sampled:
		log.Printf("wifi %s ch=%d flags=%#x n=%d dur=%s skipped=%d in %s",
			dir, ch, flags, n, dur.Round(time.Microsecond), hit.Skipped, hit.Elapsed.Round(time.Millisecond))
	default:
		log.Printf("wifi %s ch=%d flags=%#x n=%d dur=%s",
			dir, ch, flags, n, dur.Round(time.Microsecond))
	}
}
