package session

import (
	"sync"

	"google.golang.org/protobuf/proto"

	"github.com/cargadgetd/cargadgetd/internal/aapb"
)

type Handsfree interface {
	SetAddress(addr string)
	Address() string
	Available() bool
	Connect() error
	Disconnect() error
}

var (
	liveMu sync.Mutex
	liveMD *MD
)

func SetLive(m *MD) {
	liveMu.Lock()
	liveMD = m
	liveMu.Unlock()
}

func LiveCallAudio(active, useCar int) {
	liveMu.Lock()
	m := liveMD
	liveMu.Unlock()
	if m != nil {
		m.CallAudio(active, useCar)
	}
}

func LiveCarAudioOK() int {
	liveMu.Lock()
	m := liveMD
	liveMu.Unlock()
	if m == nil {
		return 0
	}
	return m.CarAudioOK()
}

func (m *MD) UseHandsfree(h Handsfree) {
	if m == nil {
		return
	}
	m.mu.Lock()
	m.hf = h
	addr := m.carAddr
	m.mu.Unlock()
	if h != nil && addr != "" {
		h.SetAddress(addr)
	}
}

func (m *MD) CarAudioOK() int {
	if m == nil {
		return 0
	}
	m.mu.Lock()
	addr := m.carAddr
	h := m.hf
	m.mu.Unlock()
	if addr == "" || h == nil || !h.Available() {
		return 0
	}
	return 1
}

func (m *MD) CallAudio(active, useCar int) {
	if m == nil {
		return
	}
	m.mu.Lock()
	h := m.hf
	m.mu.Unlock()
	if h == nil {
		return
	}
	var err error
	if active != 0 && useCar != 0 {
		err = h.Connect()
	} else {
		err = h.Disconnect()
	}
	if err != nil && m.log != nil {
		m.log.Printf("handsfree: %v", err)
	}
}

func parseCarAddress(blob []byte) string {
	var svc aapb.Service
	if proto.Unmarshal(blob, &svc) != nil || svc.GetBluetooth() == nil {
		return ""
	}
	return svc.GetBluetooth().GetCarAddress()
}
