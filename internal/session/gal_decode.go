package session

import (
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/cargadgetd/cargadgetd/internal/aapb"
)

func marshalProto(m proto.Message) []byte {
	b, err := proto.Marshal(m)
	if err != nil {
		return nil
	}
	return b
}

func optInt(p *int32) (int, bool) {
	if p == nil {
		return 0, false
	}
	return int(*p), true
}

func rawField(s *aapb.RawService, name string) ([]byte, bool) {
	if s == nil {
		return nil, false
	}
	md := s.ProtoReflect()
	fd := md.Descriptor().Fields().ByName(protoreflect.Name(name))
	if fd == nil || !md.Has(fd) {
		return nil, false
	}
	return md.Get(fd).Bytes(), true
}

func rawServiceKind(s *aapb.RawService) string {
	if s == nil {
		return ""
	}
	kind := ""
	if _, ok := rawField(s, "sensor_source"); ok {
		kind = "sensor"
	}
	if media, ok := rawField(s, "media_sink"); ok {
		kind = mediaKind(media, kind)
	}
	if _, ok := rawField(s, "input_source"); ok {
		kind = "input"
	}
	if _, ok := rawField(s, "media_source"); ok {
		kind = "media_input"
	}
	if _, ok := rawField(s, "bluetooth"); ok {
		kind = "bluetooth"
	}
	if _, ok := rawField(s, "radio"); ok {
		kind = "radio"
	}
	if _, ok := rawField(s, "navigation_status"); ok {
		kind = "navigation"
	}
	if _, ok := rawField(s, "media_playback"); ok {
		kind = "media_playback"
	}
	if _, ok := rawField(s, "phone_status"); ok {
		kind = "phone_status"
	}
	if _, ok := rawField(s, "media_browser"); ok {
		kind = "media_browser"
	}
	if _, ok := rawField(s, "vendor_extension"); ok {
		kind = "vendor"
	}
	if _, ok := rawField(s, "notification"); ok {
		kind = "notification"
	}
	if _, ok := rawField(s, "wifi_projection"); ok {
		kind = "wifi_projection"
	}
	if _, ok := rawField(s, "car_control"); ok {
		kind = "car_control"
	}
	if _, ok := rawField(s, "car_local_media"); ok {
		kind = "car_local_media"
	}
	if _, ok := rawField(s, "buffered_media"); ok {
		kind = "buffered_media"
	}
	if _, ok := rawField(s, "car_intent"); ok {
		kind = "car_intent"
	}
	return kind
}

func mediaKind(media []byte, prev string) string {
	var sink aapb.MediaSinkService
	if proto.Unmarshal(media, &sink) != nil {
		if prev == "" {
			return "media"
		}
		return prev
	}
	if len(sink.GetVideoConfigurations()) > 0 || sink.GetCodecType() == 3 {
		return "video"
	}
	if sink.GetCodecType() == 1 {
		return "audio"
	}
	if prev == "" {
		return "media"
	}
	return prev
}
