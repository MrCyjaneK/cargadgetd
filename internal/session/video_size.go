package session

import (
	"fmt"
	"strings"

	"google.golang.org/protobuf/proto"

	"github.com/cargadgetd/cargadgetd/internal/aapb"
	"github.com/cargadgetd/cargadgetd/internal/cfg"
)

// AA VideoResolution enum (aasdk proto).
const (
	VideoRes800x480   = 1
	VideoRes1280x720  = 2
	VideoRes1920x1080 = 3
)

func videoSizeForEnum(e int) (w, h int) {
	switch e {
	case VideoRes800x480:
		return 800, 480
	case VideoRes1280x720:
		return 1280, 720
	case VideoRes1920x1080:
		return 1920, 1080
	default:
		return 0, 0
	}
}

// videoCfg is one HU VideoConfig: codec bucket + total (both-sides) margins.
type videoCfg struct {
	W, H    int
	MarginW int
	MarginH int
}

func (c videoCfg) pad() (ox, oy, cw, ch int) {
	return videoPad(c.W, c.H, c.MarginW, c.MarginH)
}

func videoPad(w, h, mw, mh int) (ox, oy, cw, ch int) {
	if w < 1 {
		w = 800
	}
	if h < 1 {
		h = 480
	}
	if mw < 0 {
		mw = 0
	}
	if mh < 0 {
		mh = 0
	}
	if mw >= w || mh >= h {
		return 0, 0, w, h
	}
	return mw / 2, mh / 2, w - mw, h - mh
}

// VideoSize is the HU codec geometry after SDR (default 800×480).
func (m *MD) VideoSize() (w, h int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.videoW <= 0 || m.videoH <= 0 {
		return 800, 480
	}
	return m.videoW, m.videoH
}

// VideoPad is the letterbox inset: UI lives in [ox,oy)+[cw,ch) of the codec frame.
// margin_width/height are totals split evenly (HUIG / GAL).
func (m *MD) VideoPad() (ox, oy, cw, ch int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return videoPad(m.videoW, m.videoH, m.videoMW, m.videoMH)
}

// TouchSize is the HU InputChannel touch-screen size (0 if missing).
func (m *MD) TouchSize() (w, h int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.inputW, m.inputH
}

func parseVideoConfig(vc []byte) videoCfg {
	var c aapb.VideoConfiguration
	if proto.Unmarshal(vc, &c) != nil {
		return videoCfg{}
	}
	w, h := videoSizeForEnum(int(c.GetCodecResolution()))
	return videoCfg{W: w, H: h, MarginW: int(c.GetMarginWidth()), MarginH: int(c.GetMarginHeight())}
}

func parseMediaVideoConfigs(media []byte) []videoCfg {
	var sink aapb.MediaSinkService
	if proto.Unmarshal(media, &sink) != nil {
		return nil
	}
	var out []videoCfg
	for _, c := range sink.GetVideoConfigurations() {
		w, h := videoSizeForEnum(int(c.GetCodecResolution()))
		if w <= 0 || h <= 0 {
			continue
		}
		out = append(out, videoCfg{W: w, H: h, MarginW: int(c.GetMarginWidth()), MarginH: int(c.GetMarginHeight())})
	}
	return out
}

func parseInputScreenSize(ch []byte) (w, h int) {
	for _, raw := range inputBodies(ch) {
		if w, h = screenFromInput(raw); w > 0 && h > 0 {
			return w, h
		}
	}
	return 0, 0
}

func inputBodies(ch []byte) [][]byte {
	var svc aapb.RawService
	if proto.Unmarshal(ch, &svc) == nil {
		if in, ok := rawField(&svc, "input_source"); ok && len(in) > 0 {
			return [][]byte{in}
		}
	}
	return [][]byte{ch}
}

func screenFromInput(raw []byte) (int, int) {
	var modern aapb.InputSourceService
	_ = proto.Unmarshal(raw, &modern)
	for _, s := range modern.GetTouchscreens() {
		if s.GetWidth() > 0 && s.GetHeight() > 0 {
			return int(s.GetWidth()), int(s.GetHeight())
		}
	}
	var legacy aapb.InputSourceLegacy
	_ = proto.Unmarshal(raw, &legacy)
	for _, s := range legacy.GetTouchscreens() {
		cfg := s.GetConfig()
		if cfg.GetWidth() > 0 && cfg.GetHeight() > 0 {
			return int(cfg.GetWidth()), int(cfg.GetHeight())
		}
	}
	var screen aapb.Touchscreen
	_ = proto.Unmarshal(raw, &screen)
	if screen.GetWidth() > 0 && screen.GetHeight() > 0 {
		return int(screen.GetWidth()), int(screen.GetHeight())
	}
	var wrap aapb.TouchscreenLegacy
	_ = proto.Unmarshal(raw, &wrap)
	if cfg := wrap.GetConfig(); cfg.GetWidth() > 0 && cfg.GetHeight() > 0 {
		return int(cfg.GetWidth()), int(cfg.GetHeight())
	}
	return 0, 0
}

func parseInputButtons(ch []byte) []int {
	raw := ch
	var svc aapb.RawService
	if proto.Unmarshal(ch, &svc) == nil {
		if in, ok := rawField(&svc, "input_source"); ok && len(in) > 0 {
			raw = in
		}
	}
	var src aapb.InputSourceService
	if proto.Unmarshal(raw, &src) != nil {
		return nil
	}
	var out []int
	for _, c := range src.GetSupportedKeycodes() {
		out = append(out, int(c))
	}
	return out
}

func parsePackedVarints(b []byte) []int {
	var out []int
	i := 0
	for i < len(b) {
		v, n := readVarint(b[i:])
		if n == 0 {
			break
		}
		i += n
		out = append(out, int(v))
	}
	return out
}

// videoWant reads video.size (WxH or auto) and video.config_index.
// Unset / auto → (-1 or configured index, 0, 0).
func videoWant() (idx, w, h int) {
	v := cfg.Get().Video
	idx = v.ConfigIndex
	if idx < 0 {
		idx = -1
	}
	s := strings.TrimSpace(v.Size)
	if s == "" || strings.EqualFold(s, "auto") {
		return idx, 0, 0
	}
	var ww, hh int
	if _, err := fmt.Sscanf(s, "%dx%d", &ww, &hh); err == nil && ww > 0 && hh > 0 {
		return idx, ww, hh
	}
	return idx, 0, 0
}

// pickVideoConfig prefers an exact codec WxH. Content-rect matches are a
// fallback and take the smallest codec (Subaru lists 1080p-with-800x480-UI
// first; matching the inner UI used to select 1080p).
func pickVideoConfig(cfgs []videoCfg, w, h int) (videoCfg, int, bool) {
	if w < 1 || h < 1 {
		return videoCfg{}, 0, false
	}
	for i, c := range cfgs {
		if c.W == w && c.H == h {
			return c, i, true
		}
	}
	best := -1
	for i, c := range cfgs {
		_, _, cw, ch := c.pad()
		if cw != w || ch != h {
			continue
		}
		if best < 0 || c.W*c.H < cfgs[best].W*cfgs[best].H {
			best = i
		}
	}
	if best >= 0 {
		return cfgs[best], best, true
	}
	return videoCfg{}, 0, false
}

// selectVideoConfig picks the HU video_configs[] entry we will encode and
// declare in StartIndication (config_index).
//
// Order: explicit WxH (exact codec, else smallest content match) → explicit
// index → touch-screen match (same rule) → index 0.
func selectVideoConfig(cfgs []videoCfg, inputW, inputH, wantIdx, wantW, wantH int) (videoCfg, int) {
	if wantW > 0 && wantH > 0 {
		if c, i, ok := pickVideoConfig(cfgs, wantW, wantH); ok {
			return c, i
		}
		if len(cfgs) == 0 {
			return videoCfg{W: wantW, H: wantH}, 0
		}
	}
	if wantIdx >= 0 && wantIdx < len(cfgs) {
		return cfgs[wantIdx], wantIdx
	}
	if inputW > 0 && inputH > 0 {
		if c, i, ok := pickVideoConfig(cfgs, inputW, inputH); ok {
			return c, i
		}
		if len(cfgs) == 0 {
			return videoCfg{W: inputW, H: inputH}, 0
		}
	}
	if len(cfgs) > 0 {
		return cfgs[0], 0
	}
	return videoCfg{W: 800, H: 480}, 0
}

func formatVideoCfgs(cfgs []videoCfg) string {
	if len(cfgs) == 0 {
		return "(none)"
	}
	parts := make([]string, len(cfgs))
	for i, c := range cfgs {
		if c.MarginW != 0 || c.MarginH != 0 {
			_, _, cw, ch := c.pad()
			parts[i] = fmt.Sprintf("%d:%dx%d m=%dx%d ui=%dx%d", i, c.W, c.H, c.MarginW, c.MarginH, cw, ch)
		} else {
			parts[i] = fmt.Sprintf("%d:%dx%d", i, c.W, c.H)
		}
	}
	return strings.Join(parts, ",")
}

// MapTouch converts an HU touch into content-rectangle pixels.
// Codec-space coords are shifted by the letterbox origin; touch-screen size
// matching the content rectangle is used as-is; other sizes are scaled.
func MapTouch(x, y, ox, oy, cw, ch, codecW, codecH, inW, inH int) (int, int) {
	if cw < 1 {
		cw = 1
	}
	if ch < 1 {
		ch = 1
	}
	// Some head units omit the touchscreen size from the input SDR
	// (touch=unset). Their InputEvent coordinates are then relative to the
	// projected content area, not to the full video frame. Treat them as UI
	// pixels: subtracting the video margins shifted Y into the top letterbox
	// and clamped every touch to y=0.
	if inW <= 0 || inH <= 0 {
		inW, inH = cw, ch
	}
	switch {
	case inW == cw && inH == ch:
		// already UI pixels
	case inW == codecW && inH == codecH:
		x -= ox
		y -= oy
	default:
		x = x * cw / inW
		y = y * ch / inH
	}
	if x < 0 {
		x = 0
	}
	if y < 0 {
		y = 0
	}
	if x >= cw {
		x = cw - 1
	}
	if y >= ch {
		y = ch - 1
	}
	return x, y
}
