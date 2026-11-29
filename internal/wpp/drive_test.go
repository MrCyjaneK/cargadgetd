package wpp

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"testing"
	"time"
)

// LIVI's version request for channel 36: major 6, minor 0, 5180 MHz.
var liviVersion = []byte{0x00, 0x07, 0x00, 0x04, 0x08, 0x06, 0x10, 0x00, 0x20, 0xbc, 0x28}

func TestVersionBodyHasNoPhoneInfo(t *testing.T) {
	body := versionBody([]byte{0x08, 0x01, 0x10, 0x00, 0x18, 0x00, 0x20, 0x24})
	fields, err := parseProto(body)
	if err != nil {
		t.Fatal(err)
	}
	var major, minor, status uint64
	for _, f := range fields {
		switch f.num {
		case 1:
			major = f.u
		case 2:
			minor = f.u
		case 4:
			status = f.u
		default:
			t.Fatalf("field %d", f.num)
		}
	}
	if major != 1 || minor != 0 || status != 0 {
		t.Fatalf("major=%d minor=%d status=%d", major, minor, status)
	}
	if !bytes.Equal(startBody(), []byte{0x18, 0x00}) {
		t.Fatalf("start %x", startBody())
	}
}

func TestDriveLIVITracePingWhileJoinBlocked(t *testing.T) {
	hu, phone := net.Pipe()
	defer hu.Close()
	defer phone.Close()
	_ = hu.SetDeadline(time.Now().Add(3 * time.Second))

	release := make(chan struct{})
	entered := make(chan struct{})
	errCh := make(chan error, 1)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	go func() {
		errCh <- Drive(ctx, phone, func(current func() Setup) error {
			s := current()
			if s.SSID != "LIVI" || s.Pass != "secret" || s.BSSID != "aa:bb:cc:dd:ee:ff" || s.Security != 8 || s.IP != "10.0.0.1" || s.Port != 5277 {
				return errors.New("bad setup")
			}
			close(entered)
			<-release
			return nil
		}, nil, nil)
	}()

	if _, err := hu.Write(liviVersion); err != nil {
		t.Fatal(err)
	}
	ver := mustFrame(t, hu)
	if ver.id != idVersionR || !bytes.Contains(ver.body, []byte{0x08, 0x06}) || !bytes.Contains(ver.body, []byte{0x20, 0x00}) {
		t.Fatalf("version response id=%d body=%x", ver.id, ver.body)
	}

	start := appendKeyBytes(nil, 1, "10.0.0.1")
	start = appendKeyVarint(start, 2, 5277)
	if err := writeFrame(hu, idStart, start); err != nil {
		t.Fatal(err)
	}
	infoReq := mustFrame(t, hu)
	if infoReq.id != idInfoReq || len(infoReq.body) != 0 {
		t.Fatalf("info request id=%d body=%x", infoReq.id, infoReq.body)
	}
	mustStartReply(t, hu)

	info := appendKeyBytes(nil, 1, "LIVI")
	info = appendKeyBytes(info, 2, "secret")
	info = appendKeyBytes(info, 3, "aa:bb:cc:dd:ee:ff")
	info = appendKeyVarint(info, 4, securityWPA2)
	info = appendKeyVarint(info, 5, 0)
	if err := writeFrame(hu, idInfo, info); err != nil {
		t.Fatal(err)
	}
	select {
	case <-entered:
	case err := <-errCh:
		t.Fatal(err)
	case <-time.After(2 * time.Second):
		t.Fatal("join was not called")
	}

	if err := writeFrame(hu, idPing, []byte{0xaa}); err != nil {
		t.Fatal(err)
	}
	pong := mustFrame(t, hu)
	if pong.id != idPong || !bytes.Equal(pong.body, []byte{0xaa}) {
		t.Fatalf("pong id=%d body=%x", pong.id, pong.body)
	}
	close(release)

	st := mustFrame(t, hu)
	code, ok := statusCode(st.body)
	if st.id != idConnect || !ok || code != statusOK {
		t.Fatalf("connect id=%d ok=%v code=%d body=%x", st.id, ok, code, st.body)
	}
	_ = hu.Close()
	if err := <-errCh; err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, net.ErrClosed) && !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestDriveStartFirstSkipsVersion(t *testing.T) {
	hu, phone := net.Pipe()
	defer hu.Close()
	defer phone.Close()
	_ = hu.SetDeadline(time.Now().Add(3 * time.Second))

	errCh := make(chan error, 1)
	go func() {
		errCh <- Drive(context.Background(), phone, func(func() Setup) error { return nil }, nil, nil)
	}()

	start := appendKeyBytes(nil, 1, "192.168.43.1")
	start = appendKeyVarint(start, 2, 5277)
	if err := writeFrame(hu, idStart, start); err != nil {
		t.Fatal(err)
	}
	infoReq := mustFrame(t, hu)
	if infoReq.id != idInfoReq {
		t.Fatalf("first reply id=%d, want info request", infoReq.id)
	}
	mustStartReply(t, hu)
	info := appendKeyBytes(nil, 1, "old")
	info = appendKeyBytes(info, 2, "pw")
	info = appendKeyVarint(info, 4, securityWPA2)
	if err := writeFrame(hu, idInfo, info); err != nil {
		t.Fatal(err)
	}
	st := mustFrame(t, hu)
	code, ok := statusCode(st.body)
	if st.id != idConnect || !ok || code != statusOK {
		t.Fatalf("connect id=%d code=%d", st.id, code)
	}
	_ = hu.Close()
	<-errCh
}

func TestDriveUsesLaterStartPort(t *testing.T) {
	hu, phone := net.Pipe()
	defer hu.Close()
	defer phone.Close()
	_ = hu.SetDeadline(time.Now().Add(3 * time.Second))

	release := make(chan struct{})
	entered := make(chan struct{})
	errCh := make(chan error, 1)
	go func() {
		errCh <- Drive(context.Background(), phone, func(current func() Setup) error {
			if current().Port != 1111 {
				return errors.New("first port")
			}
			close(entered)
			<-release
			if current().Port != 2222 {
				return errors.New("stale port")
			}
			return nil
		}, nil, nil)
	}()

	start := appendKeyBytes(nil, 1, "192.168.8.1")
	start = appendKeyVarint(start, 2, 1111)
	if err := writeFrame(hu, idStart, start); err != nil {
		t.Fatal(err)
	}
	if f := mustFrame(t, hu); f.id != idInfoReq {
		t.Fatalf("info id=%d", f.id)
	}
	mustStartReply(t, hu)
	info := appendKeyBytes(nil, 1, "HU")
	info = appendKeyBytes(info, 2, "pw")
	info = appendKeyVarint(info, 4, securityWPA2)
	if err := writeFrame(hu, idInfo, info); err != nil {
		t.Fatal(err)
	}
	select {
	case <-entered:
	case err := <-errCh:
		t.Fatal(err)
	case <-time.After(2 * time.Second):
		t.Fatal("join was not called")
	}
	moved := appendKeyBytes(nil, 1, "192.168.8.1")
	moved = appendKeyVarint(moved, 2, 2222)
	if err := writeFrame(hu, idStart, moved); err != nil {
		t.Fatal(err)
	}
	if f := mustFrame(t, hu); f.id != idInfoReq {
		t.Fatalf("second info id=%d", f.id)
	}
	mustStartReply(t, hu)
	close(release)
	st := mustFrame(t, hu)
	code, ok := statusCode(st.body)
	if st.id != idConnect || !ok || code != statusOK {
		t.Fatalf("connect id=%d code=%d", st.id, code)
	}
	_ = hu.Close()
	if err := <-errCh; err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, net.ErrClosed) {
		t.Fatal(err)
	}
}

func TestDriveWaitsForWifiBeforeFollow(t *testing.T) {
	hu, phone := net.Pipe()
	defer hu.Close()
	defer phone.Close()
	_ = hu.SetDeadline(time.Now().Add(3 * time.Second))

	release := make(chan struct{})
	followed := make(chan Setup, 1)
	errCh := make(chan error, 1)
	go func() {
		errCh <- Drive(context.Background(), phone, func(func() Setup) error {
			<-release
			return nil
		}, nil, func(s Setup) error {
			followed <- s
			return nil
		})
	}()

	first := appendKeyBytes(nil, 1, "192.168.8.1")
	first = appendKeyVarint(first, 2, 1111)
	if err := writeFrame(hu, idStart, first); err != nil {
		t.Fatal(err)
	}
	if f := mustFrame(t, hu); f.id != idInfoReq {
		t.Fatalf("info id=%d", f.id)
	}
	mustStartReply(t, hu)
	info := appendKeyBytes(nil, 1, "HU")
	info = appendKeyBytes(info, 2, "pw")
	info = appendKeyVarint(info, 4, securityWPA2)
	if err := writeFrame(hu, idInfo, info); err != nil {
		t.Fatal(err)
	}
	moved := appendKeyBytes(nil, 1, "192.168.8.1")
	moved = appendKeyVarint(moved, 2, 2222)
	if err := writeFrame(hu, idStart, moved); err != nil {
		t.Fatal(err)
	}
	if f := mustFrame(t, hu); f.id != idInfoReq {
		t.Fatalf("second info id=%d", f.id)
	}
	mustStartReply(t, hu)
	select {
	case <-followed:
		t.Fatal("dialed the new port before Wi-Fi")
	case <-time.After(80 * time.Millisecond):
	}
	close(release)
	if st := mustFrame(t, hu); st.id != idConnect {
		t.Fatalf("connect id=%d", st.id)
	}
	_ = hu.Close()
	<-errCh
}

func TestDriveFollowsMovedPort(t *testing.T) {
	hu, phone := net.Pipe()
	defer hu.Close()
	defer phone.Close()
	_ = hu.SetDeadline(time.Now().Add(3 * time.Second))

	followed := make(chan Setup, 1)
	errCh := make(chan error, 1)
	go func() {
		errCh <- Drive(context.Background(), phone, func(func() Setup) error { return nil }, nil, func(s Setup) error {
			followed <- s
			return nil
		})
	}()

	first := appendKeyBytes(nil, 1, "192.168.8.1")
	first = appendKeyVarint(first, 2, 1111)
	if err := writeFrame(hu, idStart, first); err != nil {
		t.Fatal(err)
	}
	if f := mustFrame(t, hu); f.id != idInfoReq {
		t.Fatalf("info id=%d", f.id)
	}
	mustStartReply(t, hu)
	info := appendKeyBytes(nil, 1, "HU")
	info = appendKeyBytes(info, 2, "pw")
	info = appendKeyVarint(info, 4, securityWPA2)
	if err := writeFrame(hu, idInfo, info); err != nil {
		t.Fatal(err)
	}
	if st := mustFrame(t, hu); st.id != idConnect {
		t.Fatalf("connect id=%d", st.id)
	}

	moved := appendKeyBytes(nil, 1, "192.168.8.1")
	moved = appendKeyVarint(moved, 2, 2222)
	if err := writeFrame(hu, idStart, moved); err != nil {
		t.Fatal(err)
	}
	if f := mustFrame(t, hu); f.id != idInfoReq {
		t.Fatalf("second info id=%d", f.id)
	}
	mustStartReply(t, hu)
	select {
	case s := <-followed:
		if s.IP != "192.168.8.1" || s.Port != 2222 {
			t.Fatalf("%s:%d", s.IP, s.Port)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("did not follow")
	}
	if st := mustFrame(t, hu); st.id != idConnect {
		t.Fatalf("connect id=%d", st.id)
	}
	_ = hu.Close()
	<-errCh
}

func TestDriveRejectsOtherSecurity(t *testing.T) {
	hu, phone := net.Pipe()
	defer hu.Close()
	defer phone.Close()
	_ = hu.SetDeadline(time.Now().Add(3 * time.Second))

	called := make(chan struct{}, 1)
	errCh := make(chan error, 1)
	go func() {
		errCh <- Drive(context.Background(), phone, func(func() Setup) error {
			called <- struct{}{}
			return nil
		}, nil, nil)
	}()

	if _, err := hu.Write(liviVersion); err != nil {
		t.Fatal(err)
	}
	if f := mustFrame(t, hu); f.id != idVersionR {
		t.Fatalf("version id=%d", f.id)
	}
	start := appendKeyBytes(nil, 1, "10.0.0.1")
	start = appendKeyVarint(start, 2, 5277)
	if err := writeFrame(hu, idStart, start); err != nil {
		t.Fatal(err)
	}
	if f := mustFrame(t, hu); f.id != idInfoReq {
		t.Fatalf("info id=%d", f.id)
	}
	mustStartReply(t, hu)
	info := appendKeyBytes(nil, 1, "LIVI")
	info = appendKeyBytes(info, 2, "secret")
	info = appendKeyVarint(info, 4, 40)
	if err := writeFrame(hu, idInfo, info); err != nil {
		t.Fatal(err)
	}
	st := mustFrame(t, hu)
	code, ok := statusCode(st.body)
	if st.id != idConnect || !ok || code >= 0 {
		t.Fatalf("connect id=%d ok=%v code=%d", st.id, ok, code)
	}
	select {
	case <-called:
		t.Fatal("join called for security 40")
	default:
	}
	if err := <-errCh; err == nil {
		t.Fatal("expected security error")
	}
}

func TestDriveConnectStatusBeforeDial(t *testing.T) {
	hu, phone := net.Pipe()
	defer hu.Close()
	defer phone.Close()
	_ = hu.SetDeadline(time.Now().Add(3 * time.Second))

	dialed := make(chan struct{})
	errCh := make(chan error, 1)
	go func() {
		errCh <- Drive(context.Background(), phone, func(func() Setup) error { return nil }, func(func() Setup) error {
			close(dialed)
			return nil
		}, nil)
	}()

	start := appendKeyBytes(nil, 1, "192.168.8.1")
	start = appendKeyVarint(start, 2, 5277)
	if err := writeFrame(hu, idStart, start); err != nil {
		t.Fatal(err)
	}
	if f := mustFrame(t, hu); f.id != idInfoReq {
		t.Fatalf("info id=%d", f.id)
	}
	mustStartReply(t, hu)
	info := appendKeyBytes(nil, 1, "HU")
	info = appendKeyBytes(info, 2, "pw")
	info = appendKeyVarint(info, 4, securityWPA2)
	if err := writeFrame(hu, idInfo, info); err != nil {
		t.Fatal(err)
	}
	select {
	case <-dialed:
		t.Fatal("dialed before connect status")
	case <-time.After(200 * time.Millisecond):
	}
	st := mustFrame(t, hu)
	code, ok := statusCode(st.body)
	if st.id != idConnect || !ok || code != statusOK {
		t.Fatalf("connect id=%d code=%d", st.id, code)
	}
	select {
	case <-dialed:
	case <-time.After(2 * time.Second):
		t.Fatal("dial did not start")
	}
	_ = hu.Close()
	<-errCh
}

func TestStatusRoundTrip(t *testing.T) {
	for _, code := range []int32{0, -3, -11} {
		got, ok := statusCode(statusBody(code))
		if !ok || got != code {
			t.Fatalf("status %d -> %d ok=%v", code, got, ok)
		}
	}
}

func mustStartReply(t *testing.T, r io.Reader) {
	t.Helper()
	f := mustFrame(t, r)
	if f.id != idStartR || !bytes.Equal(f.body, []byte{0x18, 0x00}) {
		t.Fatalf("startr id=%d body=%x", f.id, f.body)
	}
}

func mustFrame(t *testing.T, r io.Reader) frame {
	t.Helper()
	f, err := readFrame(r)
	if err != nil {
		t.Fatal(err)
	}
	return f
}
