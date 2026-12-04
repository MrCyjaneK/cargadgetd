package session

import (
	"fmt"
	"strings"

	"google.golang.org/protobuf/proto"

	"github.com/cargadgetd/cargadgetd/internal/aapb"
	"github.com/cargadgetd/cargadgetd/internal/frame"
)

func sensorTypeName(t int) string {
	name, ok := aapb.SensorType_name[int32(t)]
	if !ok || t == int(aapb.SensorType_SENSOR_NONE) {
		return fmt.Sprintf("type=%d", t)
	}
	return name
}

func sensorBatchFieldName(fn int) string {
	if fn >= 1 && fn <= 21 {
		return sensorTypeName(fn)
	}
	return fmt.Sprintf("field%d", fn)
}

func formatSensorTypes(types []int) string {
	if len(types) == 0 {
		return "(none)"
	}
	var b strings.Builder
	for i, t := range types {
		if i > 0 {
			b.WriteByte(',')
		}
		fmt.Fprintf(&b, "%d:%s", t, sensorTypeName(t))
	}
	return b.String()
}

func drivingStatusName(v int) string {
	if v == 0 {
		return "UNRESTRICTED"
	}
	var parts []string
	if v&1 != 0 {
		parts = append(parts, "NO_VIDEO")
	}
	if v&2 != 0 {
		parts = append(parts, "NO_KEYBOARD")
	}
	if v&4 != 0 {
		parts = append(parts, "NO_VOICE")
	}
	if v&8 != 0 {
		parts = append(parts, "NO_CONFIG")
	}
	if v&16 != 0 {
		parts = append(parts, "LIMIT_MESSAGE")
	}
	if len(parts) == 0 {
		return fmt.Sprintf("%d", v)
	}
	return strings.Join(parts, "|")
}

// parseSensorTypes reads the sensor service from a channel blob.
// Head units send either repeated Sensor messages or a packed list of types.
func parseSensorTypes(ch []byte) []int {
	sc := ch
	var raw aapb.RawService
	if proto.Unmarshal(ch, &raw) == nil {
		if body, ok := rawField(&raw, "sensor_source"); ok && len(body) > 0 {
			sc = body
		}
	}
	var out []int
	seen := map[int]bool{}
	add := func(t int) {
		if t <= 0 || seen[t] {
			return
		}
		seen[t] = true
		out = append(out, t)
	}
	var nested aapb.SensorSourceService
	if proto.Unmarshal(sc, &nested) == nil && len(nested.GetSupportedSensors()) > 0 {
		for _, s := range nested.GetSupportedSensors() {
			add(int(s.GetSensorType()))
		}
		return out
	}
	var list aapb.SensorTypeList
	if proto.Unmarshal(sc, &list) == nil {
		for _, t := range list.GetSensorTypes() {
			add(int(t))
		}
	}
	return out
}

func formatSensorBatch(b []byte) string {
	if len(b) == 0 {
		return "(empty)"
	}
	var batch aapb.SensorBatch
	if proto.Unmarshal(b, &batch) != nil {
		return fmt.Sprintf("%x", b)
	}
	var parts []string
	addVals := func(fn int, vals []*aapb.SensorValue) {
		for _, v := range vals {
			inner := "0"
			if v != nil && v.Value != nil {
				inner = fmt.Sprintf("%d", v.GetValue())
			}
			parts = append(parts, fmt.Sprintf("%s=%s", sensorBatchFieldName(fn), inner))
		}
	}
	addVals(int(aapb.SensorType_SENSOR_LOCATION), batch.GetLocations())
	addVals(int(aapb.SensorType_SENSOR_COMPASS), batch.GetCompassOrientations())
	addVals(int(aapb.SensorType_SENSOR_CAR_SPEED), batch.GetSpeeds())
	addVals(int(aapb.SensorType_SENSOR_RPM), batch.GetEngineRpms())
	addVals(int(aapb.SensorType_SENSOR_ODOMETER), batch.GetOdometers())
	addVals(int(aapb.SensorType_SENSOR_FUEL_LEVEL), batch.GetFuelLevels())
	addVals(int(aapb.SensorType_SENSOR_PARKING_BRAKE), batch.GetParkingBrakes())
	addVals(int(aapb.SensorType_SENSOR_GEAR), batch.GetGears())
	addVals(int(aapb.SensorType_SENSOR_DIAGNOSTICS), batch.GetObdDiagnosticCodes())
	for _, n := range batch.GetNightModeData() {
		inner := "day"
		if n.GetNightMode() {
			inner = "night"
		}
		parts = append(parts, "NightData="+inner)
	}
	addVals(int(aapb.SensorType_SENSOR_ENVIRONMENT), batch.GetEnvironmentConditions())
	addVals(int(aapb.SensorType_SENSOR_HVAC), batch.GetHvacTemperatures())
	for _, d := range batch.GetDrivingStatuses() {
		parts = append(parts, "DrivingStatus="+drivingStatusName(int(d.GetRestrictions())))
	}
	addVals(int(aapb.SensorType_SENSOR_DEAD_RECKONING), batch.GetDeadReckonings())
	addVals(int(aapb.SensorType_SENSOR_PASSENGER), batch.GetPassengerPresences())
	addVals(int(aapb.SensorType_SENSOR_DOOR), batch.GetDoorStates())
	addVals(int(aapb.SensorType_SENSOR_LIGHT), batch.GetLightStates())
	addVals(int(aapb.SensorType_SENSOR_TIRE), batch.GetTirePressures())
	addVals(int(aapb.SensorType_SENSOR_ACCEL), batch.GetAccelerations())
	addVals(int(aapb.SensorType_SENSOR_GYRO), batch.GetRotationRates())
	addVals(int(aapb.SensorType_SENSOR_GPS), batch.GetGpsSatellites())
	if len(parts) == 0 {
		return fmt.Sprintf("%x", b)
	}
	return strings.Join(parts, " ")
}

func (m *MD) logSensorOpen(channel uint8, types []int) {
	m.log.Printf("sensor channel open ch=%d types=%s - wait for HU events (no StartRequest)", channel, formatSensorTypes(types))
}

func (m *MD) handleSensor(channel uint8, msgType uint16, body []byte) bool {
	switch msgType {
	case SensorStartRequest:
		var req aapb.SensorRequest
		_ = proto.Unmarshal(body, &req)
		st := int(req.GetSensorType())
		m.log.Printf("sensor session open ch=%d type=%d (%s) body=%x - ACK only (MD does not send SensorEvent)",
			channel, st, sensorTypeName(st), body)
		m.capturef("SENSOR_START_REQ", "ch=%d type=%d (%s) body=%x", channel, st, sensorTypeName(st), body)
		status := int32(0)
		resp := frame.PutU16(nil, SensorStartResponse)
		resp = append(resp, marshalProto(&aapb.SensorStatus{Status: &status})...)
		m.enqueueSensor(channel, frame.FlagBulk|frame.FlagEncrypted, resp)
		return true
	case SensorStartResponse:
		var ack aapb.SensorStatus
		_ = proto.Unmarshal(body, &ack)
		st := int(ack.GetStatus())
		m.log.Printf("sensor start response ch=%d status=%d body=%x", channel, st, body)
		m.capturef("SENSOR_START_RESP", "ch=%d status=%d body=%x", channel, st, body)
		return true
	case SensorEvent:
		m.log.Printf("sensor event ch=%d %s body=%x", channel, formatSensorBatch(body), body)
		m.capturef("SENSOR", "ch=%d %s body=%x", channel, formatSensorBatch(body), body)
		return true
	default:
		return false
	}
}

func (m *MD) enqueueSensor(channel, flags uint8, payload []byte) {
	msg := outMsg{channel: channel, flags: flags, payload: append([]byte{}, payload...)}
	select {
	case m.ctrlQ <- msg:
	default:
		m.log.Printf("send queue full; dropping sensor ch=%d len=%d", channel, len(payload))
	}
}
