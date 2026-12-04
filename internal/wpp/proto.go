package wpp

import (
	"errors"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/cargadgetd/cargadgetd/internal/aapb"
)

var errProto = errors.New("wpp: bad protobuf")

const (
	idStart    = 1
	idInfoReq  = 2
	idInfo     = 3
	idVersion  = 4
	idVersionR = 5
	idConnect  = 6
	idStartR   = 7
	idPing     = 8
	idPong     = 9
	idReject   = 10
)

const (
	statusOK          = 0
	statusCredentials = -3
	statusNoNetwork   = -11
	securityWPA2      = 8
)

func versionBody(req []byte) []byte {
	maj, min := int32(6), int32(0)
	var in aapb.WifiVersionRequest
	if proto.Unmarshal(req, &in) == nil {
		if in.MajorVersion != nil {
			maj = in.GetMajorVersion()
		}
		if in.MinorVersion != nil {
			min = in.GetMinorVersion()
		}
	}
	st := int32(statusOK)
	return marshalProto(&aapb.WifiVersionResponse{
		MajorVersion: &maj,
		MinorVersion: &min,
		Status:       &st,
	})
}

func startBody() []byte {
	st := int32(statusOK)
	return marshalProto(&aapb.WifiStartResponse{Status: &st})
}

func statusBody(code int32) []byte {
	return marshalProto(&aapb.WifiConnectStatus{Status: &code})
}

// pingBody is WifiPingRequest: field 1 is milliseconds since the epoch.
func pingBody(now time.Time) []byte {
	ts := now.UnixMilli()
	return marshalProto(&aapb.WifiPingRequest{TimestampMs: &ts})
}

func statusCode(body []byte) (int32, bool) {
	var st aapb.WifiConnectStatus
	if proto.Unmarshal(body, &st) != nil || st.Status == nil {
		return 0, false
	}
	return st.GetStatus(), true
}

func parseStart(body []byte) (ip string, port int, err error) {
	var req aapb.WifiStartRequest
	if proto.Unmarshal(body, &req) != nil {
		return "", 0, errProto
	}
	ip = req.GetIpAddress()
	port = int(req.GetPort())
	if ip == "" || port == 0 {
		return "", 0, errProto
	}
	return ip, port, nil
}

func parseInfo(body []byte) (ssid, pass, bssid string, security int, err error) {
	var info aapb.WifiInfoResponse
	if proto.Unmarshal(body, &info) != nil || info.SecurityMode == nil || info.GetSsid() == "" {
		return "", "", "", 0, errProto
	}
	return info.GetSsid(), info.GetPassword(), info.GetBssid(), int(info.GetSecurityMode()), nil
}

func marshalProto(m proto.Message) []byte {
	b, err := proto.Marshal(m)
	if err != nil {
		return nil
	}
	return b
}
