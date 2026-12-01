package web

import (
	"encoding/binary"
	"math"
)

// Playback normalization of stored clips. The clips on the card keep the
// level the microphone recorded; only the copy sent to the player is made
// louder, so quiet calls are audible without turning the speaker up.
const (
	// normalizeTargetDBFS is where the loud part of a clip ends up.
	normalizeTargetDBFS = -1.0
	// normalizeMaxGainDB caps the boost so a clip of near-silence plays as
	// quiet noise instead of loud hiss.
	normalizeMaxGainDB = 30.0
	// normalizePercentile measures the clip's level below its loudest few
	// samples: a click or a knock on the housing would otherwise set the
	// level and block the boost for the call next to it.
	normalizePercentile = 0.999
	// normalizeMinGainDB skips clips that are already loud enough.
	normalizeMinGainDB = 0.5
	// normalizeMaxBytes bounds the clip read into memory; larger files are
	// streamed unchanged.
	normalizeMaxBytes = 16 << 20
)

// normalizeWAV returns a louder copy of a 16-bit PCM WAV and true, or nil and
// false when the clip is left as it is: not 16-bit PCM, silent, or already
// loud enough. Samples above the target (the few loudest the percentile does
// not count) pass a soft limiter instead of clipping.
func normalizeWAV(raw []byte) ([]byte, bool) {
	start, end, ok := wavPCM16Data(raw)
	if !ok || end-start < 2 {
		return nil, false
	}

	// Histogram of |sample| instead of sorting: one pass, no allocation per sample.
	var hist [32769]int
	n := (end - start) / 2
	for i := start; i+1 < end; i += 2 {
		v := int(int16(binary.LittleEndian.Uint16(raw[i:])))
		if v < 0 {
			v = -v
		}
		hist[v]++
	}
	want := int(math.Ceil(normalizePercentile * float64(n)))
	level, seen := 0, 0
	for v, c := range hist {
		seen += c
		if seen >= want {
			level = v
			break
		}
	}
	if level == 0 {
		return nil, false
	}

	const full = 32767.0
	target := full * math.Pow(10, normalizeTargetDBFS/20)
	gain := math.Min(target/float64(level), math.Pow(10, normalizeMaxGainDB/20))
	if gain < math.Pow(10, normalizeMinGainDB/20) {
		return nil, false
	}

	out := make([]byte, len(raw))
	copy(out, raw)
	headroom := full - target
	for i := start; i+1 < end; i += 2 {
		y := float64(int16(binary.LittleEndian.Uint16(raw[i:]))) * gain
		if a := math.Abs(y); a > target {
			// Slope 1 at the knee, approaching full scale but never reaching it.
			a = target + headroom*math.Tanh((a-target)/headroom)
			y = math.Copysign(a, y)
		}
		binary.LittleEndian.PutUint16(out[i:], uint16(int16(math.Round(y))))
	}
	return out, true
}

// wavPCM16Data locates the sample bytes [start, end) of a RIFF/WAVE file whose
// fmt chunk is plain 16-bit PCM.
func wavPCM16Data(raw []byte) (start, end int, ok bool) {
	if len(raw) < 12 || string(raw[0:4]) != "RIFF" || string(raw[8:12]) != "WAVE" {
		return 0, 0, false
	}
	pcm16 := false
	for off := 12; off+8 <= len(raw); {
		id := string(raw[off : off+4])
		size := int(binary.LittleEndian.Uint32(raw[off+4:]))
		body := off + 8
		if size < 0 || body+size > len(raw) {
			size = len(raw) - body // truncated last chunk: use what is there
		}
		switch id {
		case "fmt ":
			if size < 16 {
				return 0, 0, false
			}
			format := binary.LittleEndian.Uint16(raw[body:])
			bits := binary.LittleEndian.Uint16(raw[body+14:])
			pcm16 = format == 1 && bits == 16
		case "data":
			if !pcm16 {
				return 0, 0, false
			}
			return body, body + size&^1, true
		}
		off = body + size + size&1 // chunks are padded to an even size
	}
	return 0, 0, false
}
