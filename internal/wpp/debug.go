package wpp

import (
	"fmt"
	"log"
	"time"

	"github.com/cargadgetd/cargadgetd/internal/cfg"
	"github.com/cargadgetd/cargadgetd/internal/debuglog"
)

var btDbg debuglog.Table

func frameName(id uint16) string {
	switch id {
	case idStart:
		return "start"
	case idInfoReq:
		return "inforeq"
	case idInfo:
		return "info"
	case idVersion:
		return "version"
	case idVersionR:
		return "versionr"
	case idConnect:
		return "connect"
	case idStartR:
		return "startr"
	case idPing:
		return "ping"
	case idPong:
		return "pong"
	case idReject:
		return "reject"
	default:
		return fmt.Sprintf("%d", id)
	}
}

func debugWPP(dir string, id uint16, body []byte, dur time.Duration) {
	if !cfg.Get().Daemon.Debug {
		return
	}
	name := frameName(id)
	hit := btDbg.Next(dir+"/"+name, time.Now())
	if !hit.Emit {
		return
	}
	switch {
	case hit.Announce:
		log.Printf("bt %s id=%s len=%d dur=%s head=%x (further packets ignored)",
			dir, name, len(body), dur.Round(time.Microsecond), debuglog.Head(body, debuglog.HeadN))
	case hit.Sampled:
		log.Printf("bt %s id=%s len=%d dur=%s skipped=%d in %s",
			dir, name, len(body), dur.Round(time.Microsecond), hit.Skipped, hit.Elapsed.Round(time.Millisecond))
	default:
		log.Printf("bt %s id=%s len=%d dur=%s head=%x",
			dir, name, len(body), dur.Round(time.Microsecond), debuglog.Head(body, debuglog.HeadN))
	}
}
