package gps

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/cargadgetd/cargadgetd/internal/sessionbus"
)

// refHold is the GeoClue reference. Hybris counts references per bus
// connection and drops them when that connection disappears, so closing
// the socket releases the GPS chip even if this process is killed.
type refHold interface {
	Hold(dest, path string) error
	Release()
}

// caller is the session connection the position and satellite reads use.
// It is the same connection as the reference, so one close drops both.
type caller interface {
	Call(dest, path, method string, out ...any) error
}

type nopHold struct{}

func (nopHold) Hold(string, string) error { return fmt.Errorf("no session bus") }
func (nopHold) Release()                  {}

type liveHold struct {
	conn *dbus.Conn
	refs [][2]string
}

func (h *liveHold) Hold(dest, path string) error {
	if h == nil || h.conn == nil {
		return fmt.Errorf("no session bus")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	err := h.conn.Object(dest, dbus.ObjectPath(path)).CallWithContext(ctx, "org.freedesktop.Geoclue.AddReference", 0).Store()
	if err != nil {
		return err
	}
	h.refs = append(h.refs, [2]string{dest, path})
	return nil
}

func (h *liveHold) Release() {
	if h == nil || h.conn == nil {
		return
	}
	for _, r := range h.refs {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		err := h.conn.Object(r[0], dbus.ObjectPath(r[1])).CallWithContext(ctx, "org.freedesktop.Geoclue.RemoveReference", 0).Store()
		cancel()
		if err != nil {
			log.Printf("gps: release %s: %v", r[0], err)
		}
	}
	h.refs = nil
	h.conn.Close()
	h.conn = nil
}

func (h *liveHold) Call(dest, path, method string, out ...any) error {
	if h == nil || h.conn == nil {
		return fmt.Errorf("no session bus")
	}
	ctx, cancel := context.WithTimeout(context.Background(), callMax)
	defer cancel()
	return h.conn.Object(dest, dbus.ObjectPath(path)).CallWithContext(ctx, method, 0).Store(out...)
}

func dialSession() (*liveHold, error) {
	sock := sessionbus.Socket()
	if sock == "" {
		return nil, fmt.Errorf("no session bus socket")
	}
	conn, err := dbus.Connect("unix:path=" + sock)
	if err != nil {
		return nil, err
	}
	return &liveHold{conn: conn}, nil
}

var dialHold = func() refHold {
	c, err := dialSession()
	if err != nil {
		log.Printf("gps: bus: %v", err)
		return nopHold{}
	}
	return c
}
