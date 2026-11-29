//go:build linux

package wpp

import (
	"context"
	"fmt"
	"strings"

	"github.com/godbus/dbus/v5"
)

// Wait blocks until BlueZ reports that the adapter changed power or this
// peer connected, paired, or appeared. There is no timer. The read sits in
// the daemon until a matching signal arrives.
func Wait(mac string) error {
	conn, err := dbus.ConnectSystemBus()
	if err != nil {
		return fmt.Errorf("wpp: system bus: %w", err)
	}
	defer conn.Close()
	rules := [][]dbus.MatchOption{
		{
			dbus.WithMatchSender("org.bluez"),
			dbus.WithMatchInterface("org.freedesktop.DBus.Properties"),
			dbus.WithMatchMember("PropertiesChanged"),
		},
		{
			dbus.WithMatchSender("org.bluez"),
			dbus.WithMatchInterface("org.freedesktop.DBus.ObjectManager"),
			dbus.WithMatchMember("InterfacesAdded"),
		},
	}
	for _, rule := range rules {
		if err := conn.AddMatchSignal(rule...); err != nil {
			return fmt.Errorf("wpp: bluetooth wait: %w", err)
		}
	}
	ch := make(chan *dbus.Signal, 16)
	conn.Signal(ch)
	dev := "dev_" + devSuffix(mac)
	for sig := range ch {
		if wakeSignal(sig, dev) {
			return nil
		}
	}
	return fmt.Errorf("wpp: bluetooth wait: system bus closed")
}

func wakeSignal(sig *dbus.Signal, dev string) bool {
	if sig == nil {
		return false
	}
	switch sig.Name {
	case "org.freedesktop.DBus.Properties.PropertiesChanged":
		if len(sig.Body) < 2 {
			return false
		}
		changed, ok := sig.Body[1].(map[string]dbus.Variant)
		if !ok {
			return false
		}
		if _, ok := changed["Powered"]; ok {
			return true
		}
		if dev == "" || !strings.Contains(string(sig.Path), dev) {
			return false
		}
		_, conn := changed["Connected"]
		_, paired := changed["Paired"]
		return conn || paired
	case "org.freedesktop.DBus.ObjectManager.InterfacesAdded":
		if len(sig.Body) < 1 || dev == "" {
			return false
		}
		path, ok := sig.Body[0].(dbus.ObjectPath)
		if !ok {
			return false
		}
		return strings.Contains(string(path), dev)
	default:
		return false
	}
}

func getProp(ctx context.Context, path, iface, name string) (dbus.Variant, error) {
	conn, err := dbus.ConnectSystemBus()
	if err != nil {
		return dbus.Variant{}, fmt.Errorf("wpp: system bus: %w", err)
	}
	defer conn.Close()
	var v dbus.Variant
	err = conn.Object("org.bluez", dbus.ObjectPath(path)).CallWithContext(ctx, "org.freedesktop.DBus.Properties.Get", 0, iface, name).Store(&v)
	if err != nil {
		if ctx.Err() != nil {
			return dbus.Variant{}, ctx.Err()
		}
		return dbus.Variant{}, err
	}
	return v, nil
}

func propString(ctx context.Context, path, iface, name string) (string, error) {
	v, err := getProp(ctx, path, iface, name)
	if err != nil {
		return "", err
	}
	s, ok := v.Value().(string)
	if !ok {
		return "", fmt.Errorf("wpp: %s is %T", name, v.Value())
	}
	return s, nil
}

func propBool(ctx context.Context, path, iface, name string) (bool, error) {
	v, err := getProp(ctx, path, iface, name)
	if err != nil {
		return false, err
	}
	b, ok := v.Value().(bool)
	if !ok {
		return false, fmt.Errorf("wpp: %s is %T", name, v.Value())
	}
	return b, nil
}
