package wpp

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"log"
	"sync"
	"time"
)

type Setup struct {
	SSID, Pass, BSSID string
	Security          int
	IP                string
	Port              int
}

var pingEvery = time.Second

// Drive runs one Bluetooth session. join reports when the phone is on the
// head unit's Wi-Fi. project dials the projection socket after the connect
// status has been sent. follow dials a replacement socket once one is up.
func Drive(ctx context.Context, rw io.ReadWriter, join func(func() Setup) error, project func(func() Setup) error, follow func(Setup) error) error {
	frames := make(chan frame, 8)
	readErr := make(chan error, 1)
	go func() {
		for {
			f, err := readFrame(rw)
			if err != nil {
				readErr <- err
				return
			}
			frames <- f
		}
	}()

	var mu sync.Mutex
	var setup Setup
	current := func() Setup {
		mu.Lock()
		defer mu.Unlock()
		return setup
	}
	var haveStart bool
	joinErr := make(chan error, 1)
	projectErr := make(chan error, 1)
	var joined bool
	// linked is set once a projection socket is up. A new start before that
	// only updates the port; the dial reads it after Wi-Fi connects.
	var linked bool
	var ping <-chan time.Time
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ping:
			if err := writeFrame(rw, idPing, pingBody(time.Now())); err != nil {
				return err
			}
		case err := <-readErr:
			return err
		case err := <-joinErr:
			joinErr = nil
			if err != nil {
				_ = writeFrame(rw, idConnect, statusBody(statusNoNetwork))
				return err
			}
			if err := writeFrame(rw, idConnect, statusBody(statusOK)); err != nil {
				return err
			}
			if project == nil {
				linked = true
				continue
			}
			go func() { projectErr <- project(current) }()
		case err := <-projectErr:
			projectErr = nil
			if err != nil {
				return err
			}
			linked = true
		case f := <-frames:
			switch f.id {
			case idPing:
				if err := writeFrame(rw, idPong, f.body); err != nil {
					return err
				}
			case idVersion:
				if err := writeFrame(rw, idVersionR, versionBody(f.body)); err != nil {
					return err
				}
				if ping == nil {
					t := time.NewTicker(pingEvery)
					defer t.Stop()
					ping = t.C
				}
			case idPong:
			case idStart:
				ip, port, err := parseStart(f.body)
				if err != nil {
					return err
				}
				mu.Lock()
				restart := linked && setup.Port != 0
				if setup.Port != 0 && (setup.IP != ip || setup.Port != port) {
					log.Printf("wpp: head unit moved to %s:%d", ip, port)
				} else if restart {
					log.Printf("wpp: head unit restarted projection at %s:%d", ip, port)
				}
				setup.IP, setup.Port = ip, port
				snap := setup
				mu.Unlock()
				haveStart = true
				if err := writeFrame(rw, idInfoReq, nil); err != nil {
					return err
				}
				// Android Auto sends this success with no address, before the
				// credentials come back.
				if err := writeFrame(rw, idStartR, startBody()); err != nil {
					return err
				}
				if restart && follow != nil {
					if err := follow(snap); err != nil {
						log.Printf("wpp: follow %s:%d: %v", snap.IP, snap.Port, err)
						continue
					}
					if err := writeFrame(rw, idConnect, statusBody(statusOK)); err != nil {
						return err
					}
				}
			case idInfo:
				if !haveStart {
					return fmt.Errorf("wpp: info before start")
				}
				ssid, pass, bssid, sec, err := parseInfo(f.body)
				if err != nil {
					return err
				}
				mu.Lock()
				setup.SSID, setup.Pass, setup.BSSID, setup.Security = ssid, pass, bssid, sec
				mu.Unlock()
				if sec != securityWPA2 {
					_ = writeFrame(rw, idConnect, statusBody(statusCredentials))
					return fmt.Errorf("wpp: security mode %d", sec)
				}
				if joined {
					continue
				}
				joined = true
				go func() { joinErr <- join(current) }()
			case idReject:
				return fmt.Errorf("wpp: connection rejected")
			}
		}
	}
}

type frame struct {
	id   uint16
	body []byte
}

func readFrame(r io.Reader) (frame, error) {
	start := time.Now()
	var hdr [4]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return frame{}, err
	}
	n := int(binary.BigEndian.Uint16(hdr[:2]))
	body := make([]byte, n)
	if _, err := io.ReadFull(r, body); err != nil {
		return frame{}, err
	}
	f := frame{id: binary.BigEndian.Uint16(hdr[2:]), body: body}
	debugWPP("rx", f.id, f.body, time.Since(start))
	return f, nil
}

func writeFrame(w io.Writer, id uint16, body []byte) error {
	buf := make([]byte, 4+len(body))
	binary.BigEndian.PutUint16(buf[:2], uint16(len(body)))
	binary.BigEndian.PutUint16(buf[2:], id)
	copy(buf[4:], body)
	start := time.Now()
	_, err := w.Write(buf)
	if err != nil {
		return err
	}
	debugWPP("tx", id, body, time.Since(start))
	return nil
}
