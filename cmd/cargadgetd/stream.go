package main

import (
	"errors"
	"log"
	"sync/atomic"
	"time"

	"github.com/cargadgetd/cargadgetd/internal/session"
)

type frameEncoder interface {
	Encode(now time.Time) ([]byte, error)
	ForceIDR()
	NotePipeSlow()
}

type frameClock struct {
	period  time.Duration
	next    time.Time
	ts      uint64
	skips   uint64
	videoTS *atomic.Uint64
}

func (c *frameClock) advance(countSkips bool) time.Time {
	now := time.Now()
	if wait := c.next.Sub(now); wait > 0 {
		time.Sleep(wait)
		now = time.Now()
	} else if lag := now.Sub(c.next); lag >= c.period {
		skip := int(lag / c.period)
		c.ts += uint64(skip) * uint64(c.period/time.Microsecond)
		c.next = now
		if countSkips {
			c.skips += uint64(skip)
			if c.skips <= 5 || c.skips%50 == 0 {
				log.Printf("video catch-up: skipped %d ticks (total_skip=%d)", skip, c.skips)
			}
		}
	}
	c.ts += uint64(c.period / time.Microsecond)
	c.videoTS.Store(c.ts)
	return now
}

type videoLoop struct {
	md        *session.MD
	enc       frameEncoder
	clock     frameClock
	pcm       *pcmOut
	usb       bool
	errCh     <-chan error
	streaming bool
	started   bool
	drops     uint64
}

func runVideoLoop(md *session.MD, enc frameEncoder, pcm *pcmOut, usb bool, period time.Duration, errCh <-chan error) {
	v := &videoLoop{
		md: md, enc: enc, pcm: pcm, usb: usb, errCh: errCh,
		streaming: true,
		clock: frameClock{
			period:  period,
			next:    time.Now(),
			videoTS: &pcm.videoTS,
		},
	}
	v.pcm.startUSB()
	v.run()
}

func (v *videoLoop) run() {
	for {
		select {
		case err := <-v.errCh:
			log.Printf("session: %v", err)
			return
		default:
		}
		if !v.md.VideoStreaming() {
			v.hold()
			continue
		}
		v.keyframe()
		if v.sendFrame(v.clock.advance(true)) {
			return
		}
	}
}

func (v *videoLoop) hold() {
	if v.streaming {
		v.streaming = false
		log.Printf("video paused (MediaStop/focus loss) - waiting for StartInd")
	}
	if v.usb {
		time.Sleep(50 * time.Millisecond)
		v.clock.next = time.Now()
		return
	}
	v.clock.advance(false)
	v.pcm.withVideo(v.clock.ts)
	v.clock.next = v.clock.next.Add(v.clock.period)
}

func (v *videoLoop) keyframe() {
	wasPaused := !v.streaming
	force := v.md.ConsumeForceVideoIDR()
	if !wasPaused && !force {
		return
	}
	if wasPaused {
		v.clock.next = time.Now()
	}
	v.streaming = true
	v.enc.ForceIDR()
	log.Printf("video resume - IDR after HU StartInd/focus")
}

func (v *videoLoop) sendFrame(now time.Time) bool {
	if stop, skip := v.reserve(); stop || skip {
		return stop
	}
	au, err := v.enc.Encode(now)
	if err != nil || len(au) == 0 {
		if v.usb {
			v.md.ReleaseVideoCredit()
		}
		if err != nil {
			log.Printf("live encode: %v", err)
		}
		v.clock.next = v.clock.next.Add(v.clock.period)
		return false
	}
	t0 := time.Now()
	if err = v.sendAU(au); err != nil {
		v.noteSendErr(err, len(au), time.Since(t0))
		v.clock.next = v.clock.next.Add(v.clock.period)
		return false
	}
	v.noteFirst()
	if d := time.Since(t0); d > 100*time.Millisecond {
		log.Printf("send h264 slow: au=%dB wait=%v", len(au), d.Round(time.Millisecond))
		if d > 150*time.Millisecond {
			v.enc.NotePipeSlow()
		}
	}
	v.pcm.withVideo(v.clock.ts)
	v.clock.next = v.clock.next.Add(v.clock.period)
	return false
}

func (v *videoLoop) reserve() (stop, skip bool) {
	if !v.usb {
		return false, false
	}
	wait := v.clock.period
	if time.Now().After(v.clock.next) {
		wait = 0
	}
	err := v.md.ReserveVideoCredit(wait)
	if err == nil {
		return false, false
	}
	if errors.Is(err, session.ErrNoVideoCredit) {
		if v.md.GiveUpVideoAck(session.VideoAckGiveUp) {
			v.enc.NotePipeSlow()
			v.enc.ForceIDR()
		}
		v.drops++
		if v.drops <= 5 || v.drops%50 == 0 {
			log.Printf("video drop: waiting MediaAck (dropped=%d last_ack_age=%s)",
				v.drops, v.md.LastVideoAckAgeLabel())
		}
		v.clock.next = v.clock.next.Add(v.clock.period)
		return false, true
	}
	log.Printf("video credit: %v", err)
	if err.Error() == "session done" {
		return true, false
	}
	v.clock.next = v.clock.next.Add(v.clock.period)
	return false, true
}

func (v *videoLoop) sendAU(au []byte) error {
	if v.usb {
		return v.md.SendH264Reserved(v.clock.ts, au)
	}
	_, err := v.md.SendH264Credit(v.clock.ts, au)
	return err
}

func (v *videoLoop) noteSendErr(err error, n int, wait time.Duration) {
	if errors.Is(err, session.ErrNoVideoCredit) {
		v.drops++
		if v.drops <= 5 || v.drops%50 == 0 {
			log.Printf("video hold: skip frame (waiting MediaAck, total_hold=%d)", v.drops)
		}
		return
	}
	log.Printf("send h264: %v (au=%dB wait=%v)", err, n, wait.Round(time.Millisecond))
}

func (v *videoLoop) noteFirst() {
	if v.started {
		return
	}
	v.started = true
	log.Printf("first video AU on wire")
	v.pcm.kickOpen()
}
