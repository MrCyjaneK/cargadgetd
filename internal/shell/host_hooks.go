package shell

import "sync"

var (
	hostMu         sync.Mutex
	hostAttention  func(appID string, kind int)
	hostCallAudio  func(active, useCar int)
	hostCarAudioOK func() int
)

// SetAttentionHandler receives app attention requests from plugins.
// A nil handler drops the request.
func SetAttentionHandler(fn func(appID string, kind int)) {
	hostMu.Lock()
	hostAttention = fn
	hostMu.Unlock()
}

// SetCallAudioHandler receives call-audio requests from plugins.
func SetCallAudioHandler(fn func(active, useCar int)) {
	hostMu.Lock()
	hostCallAudio = fn
	hostMu.Unlock()
}

// SetCarAudioOK reports whether the current session can put a call on the car.
func SetCarAudioOK(fn func() int) {
	hostMu.Lock()
	hostCarAudioOK = fn
	hostMu.Unlock()
}

func dispatchAttention(appID string, kind int) {
	hostMu.Lock()
	fn := hostAttention
	hostMu.Unlock()
	if fn != nil {
		fn(appID, kind)
	}
}

func dispatchCallAudio(active, useCar int) {
	hostMu.Lock()
	fn := hostCallAudio
	hostMu.Unlock()
	if fn != nil {
		fn(active, useCar)
	}
}

func dispatchCarAudioOK() int {
	hostMu.Lock()
	fn := hostCarAudioOK
	hostMu.Unlock()
	if fn == nil {
		return 0
	}
	return fn()
}
