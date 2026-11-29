//go:build linux

package wpp

import (
	"testing"

	"github.com/godbus/dbus/v5"
)

func TestWakeSignal(t *testing.T) {
	dev := "dev_DC_56_7B_68_B1_28"
	rssi := &dbus.Signal{
		Path: dbus.ObjectPath("/org/bluez/hci1/" + dev),
		Name: "org.freedesktop.DBus.Properties.PropertiesChanged",
		Body: []any{"org.bluez.Device1", map[string]dbus.Variant{"RSSI": dbus.MakeVariant(int16(-40))}, []string{}},
	}
	if wakeSignal(rssi, dev) {
		t.Fatal("rssi")
	}
	powered := &dbus.Signal{
		Path: "/org/bluez/hci1",
		Name: "org.freedesktop.DBus.Properties.PropertiesChanged",
		Body: []any{"org.bluez.Adapter1", map[string]dbus.Variant{"Powered": dbus.MakeVariant(true)}, []string{}},
	}
	if !wakeSignal(powered, dev) {
		t.Fatal("powered")
	}
	conn := &dbus.Signal{
		Path: dbus.ObjectPath("/org/bluez/hci1/" + dev),
		Name: "org.freedesktop.DBus.Properties.PropertiesChanged",
		Body: []any{"org.bluez.Device1", map[string]dbus.Variant{"Connected": dbus.MakeVariant(true)}, []string{}},
	}
	if !wakeSignal(conn, dev) {
		t.Fatal("connected")
	}
	paired := &dbus.Signal{
		Path: dbus.ObjectPath("/org/bluez/hci1/" + dev),
		Name: "org.freedesktop.DBus.Properties.PropertiesChanged",
		Body: []any{"org.bluez.Device1", map[string]dbus.Variant{"Paired": dbus.MakeVariant(true)}, []string{}},
	}
	if !wakeSignal(paired, dev) {
		t.Fatal("paired")
	}
	other := &dbus.Signal{
		Path: "/org/bluez/hci1/dev_11_22_33_44_55_66",
		Name: "org.freedesktop.DBus.Properties.PropertiesChanged",
		Body: []any{"org.bluez.Device1", map[string]dbus.Variant{"Connected": dbus.MakeVariant(true)}, []string{}},
	}
	if wakeSignal(other, dev) {
		t.Fatal("other device")
	}
	added := &dbus.Signal{
		Path: "/",
		Name: "org.freedesktop.DBus.ObjectManager.InterfacesAdded",
		Body: []any{dbus.ObjectPath("/org/bluez/hci1/" + dev), map[string]map[string]dbus.Variant{}},
	}
	if !wakeSignal(added, dev) {
		t.Fatal("added")
	}
}

func TestSystemBusConnect(t *testing.T) {
	conn, err := dbus.ConnectSystemBus()
	if err != nil {
		t.Skip(err)
	}
	defer conn.Close()
	if err := conn.AddMatchSignal(dbus.WithMatchSender("org.bluez")); err != nil {
		t.Fatal(err)
	}
}
