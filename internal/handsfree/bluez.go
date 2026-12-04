package handsfree

import (
	"fmt"
	"strings"
	"sync"

	"github.com/godbus/dbus/v5"
)

const ProfileHFP = "0000111e-0000-1000-8000-00805f9b34fb"

type BlueZ struct {
	mu   sync.Mutex
	addr string
	dial func() (*dbus.Conn, error)
}

func NewBlueZ() *BlueZ {
	return &BlueZ{dial: dbus.SystemBus}
}

func (b *BlueZ) SetAddress(addr string) {
	if b == nil {
		return
	}
	b.mu.Lock()
	b.addr = strings.ToUpper(strings.TrimSpace(addr))
	b.mu.Unlock()
}

func (b *BlueZ) Address() string {
	if b == nil {
		return ""
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.addr
}

func (b *BlueZ) Available() bool {
	if b.Address() == "" {
		return false
	}
	paired, err := b.paired()
	return err == nil && paired
}

func (b *BlueZ) Connect() error {
	if b.Address() == "" {
		return fmt.Errorf("handsfree: no car address")
	}
	return b.call("org.bluez.Device1.ConnectProfile", ProfileHFP)
}

func (b *BlueZ) Disconnect() error {
	if b.Address() == "" {
		return nil
	}
	err := b.call("org.bluez.Device1.DisconnectProfile", ProfileHFP)
	if err == nil {
		return nil
	}
	msg := err.Error()
	if strings.Contains(msg, "Not Connected") || strings.Contains(msg, "Does Not Exist") {
		return nil
	}
	return err
}

func (b *BlueZ) paired() (bool, error) {
	conn, path, err := b.device()
	if err != nil {
		return false, err
	}
	v, err := conn.Object("org.bluez", path).GetProperty("org.bluez.Device1.Paired")
	if err != nil {
		return false, err
	}
	paired, ok := v.Value().(bool)
	if !ok {
		return false, fmt.Errorf("handsfree: paired property %T", v.Value())
	}
	return paired, nil
}

func (b *BlueZ) call(method, uuid string) error {
	conn, path, err := b.device()
	if err != nil {
		return err
	}
	return conn.Object("org.bluez", path).Call(method, 0, uuid).Store()
}

func (b *BlueZ) device() (*dbus.Conn, dbus.ObjectPath, error) {
	want := b.Address()
	if want == "" {
		return nil, "", fmt.Errorf("handsfree: no car address")
	}
	conn, err := b.dial()
	if err != nil {
		return nil, "", err
	}
	var objs map[dbus.ObjectPath]map[string]map[string]dbus.Variant
	err = conn.Object("org.bluez", "/").Call("org.freedesktop.DBus.ObjectManager.GetManagedObjects", 0).Store(&objs)
	if err != nil {
		return nil, "", err
	}
	for path, ifaces := range objs {
		dev := ifaces["org.bluez.Device1"]
		if dev == nil {
			continue
		}
		addr, _ := dev["Address"].Value().(string)
		if strings.EqualFold(addr, want) {
			return conn, path, nil
		}
	}
	return nil, "", fmt.Errorf("handsfree: %s is not bonded", want)
}
