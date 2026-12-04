package main

import (
	"errors"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"github.com/cargadgetd/cargadgetd/internal/session"
	"github.com/cargadgetd/cargadgetd/internal/shell"
)

type pcmOut struct {
	md       *session.MD
	ui       *shell.Shell
	usb      bool
	want     bool
	tick     time.Duration
	channels int
	rate     int
	buf      []int16
	dump     *pcmDumper

	mu     sync.Mutex
	ts     uint64
	tsInit bool
	opened atomic.Bool
	openMu sync.Mutex

	videoTS   atomic.Uint64
	coolUntil atomic.Int64
	coolN     atomic.Uint64
	kick      chan struct{}
}

func newPCMOut(md *session.MD, ui *shell.Shell, usb, want bool, tick time.Duration, channels, rate int, buf []int16) *pcmOut {
	return &pcmOut{
		md: md, ui: ui, usb: usb, want: want, tick: tick,
		channels: channels, rate: rate, buf: buf,
		dump: newPCMDumper("usb"),
		kick: make(chan struct{}, 1),
	}
}

func (p *pcmOut) close() { p.dump.close() }

func (p *pcmOut) arm() {
	p.ui.Mixer().SetOnPlay(func() {
		p.kickOpen()
	})
	go func() {
		for {
			select {
			case <-p.md.Done():
				return
			case <-p.kick:
				p.ensureOpen()
			}
		}
	}()
}

func (p *pcmOut) kickOpen() {
	if !p.want {
		return
	}
	select {
	case p.kick <- struct{}{}:
	default:
	}
}

func (p *pcmOut) ensureOpen() {
	if !p.want {
		return
	}
	p.openMu.Lock()
	defer p.openMu.Unlock()
	if p.opened.Load() {
		return
	}
	if p.usb {
		_ = p.md.WaitVideoAcked(2 * time.Second)
	}
	if err := p.md.OpenAudio(); err != nil {
		log.Printf("audio: open failed: %v", err)
		return
	}
	p.opened.Store(true)
	p.mu.Lock()
	p.tsInit = false
	p.mu.Unlock()
	log.Printf("audio: opened (silence until an app plays)")
}

func (p *pcmOut) send(chunks int, baseTS uint64) {
	if !p.want || !p.opened.Load() || !p.md.AudioFocusGranted() {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.tsInit {
		p.ts = baseTS
		p.tsInit = true
		log.Printf("audio clock sync: audioTS=%d (video ts)", p.ts)
	}
	step := uint64(p.tick / time.Microsecond)
	for i := 0; i < chunks; i++ {
		if p.usb && p.md.AudioInFlight() >= int(session.MaxUSBAudioInFlight) {
			return
		}
		p.ts += step
		p.ui.Mixer().Mix(p.buf)
		p.dump.write(p.buf, p.channels, p.rate)
		if err := p.md.SendPCM(p.ts, shell.PCM16LE(p.buf)); err != nil {
			if errors.Is(err, session.ErrNoAudioCredit) {
				return
			}
			log.Printf("send pcm: %v", err)
			return
		}
	}
}

func (p *pcmOut) withVideo(ts uint64) {
	if p.usb {
		return
	}
	p.send(1, ts)
}

func (p *pcmOut) startUSB() {
	if !p.usb || !p.want {
		return
	}
	go func() {
		tick := time.NewTicker(p.tick)
		defer tick.Stop()
		for {
			select {
			case <-p.md.Done():
				return
			case <-tick.C:
				if !p.opened.Load() || !p.md.AudioFocusGranted() {
					continue
				}
				if until := p.coolUntil.Load(); until != 0 && time.Now().UnixNano() < until {
					continue
				}
				p.send(1, p.videoTS.Load())
				if p.md.AudioInFlight() >= int(session.MaxUSBAudioInFlight) {
					if err := p.md.WaitAudioCredit(p.tick + 20*time.Millisecond); err != nil {
						p.stall("audio ticker")
					}
				}
			}
		}
	}()
}

func (p *pcmOut) stall(reason string) {
	p.md.AbandonAudioCredit(reason)
	n := p.coolN.Add(1)
	p.coolUntil.Store(time.Now().Add(2 * time.Second).UnixNano())
	if n <= 5 || n%25 == 0 {
		log.Printf("audio ack slow - cool-and-retry (n=%d)", n)
	}
}
