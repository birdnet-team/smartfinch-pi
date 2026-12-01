package web

import (
	"bytes"
	"encoding/binary"
	"io"
	"log"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/birdnet-team/smartfinch-pi/internal/birdnet"
	"github.com/birdnet-team/smartfinch-pi/internal/config"
	"github.com/birdnet-team/smartfinch-pi/internal/system"
)

// testWAV builds a mono 48 kHz WAV like the clips the manager writes, with an
// extra chunk before "data" to exercise the chunk walk.
func testWAV(bits uint16, samples []int16) []byte {
	var data bytes.Buffer
	for _, s := range samples {
		_ = binary.Write(&data, binary.LittleEndian, s)
	}
	var b bytes.Buffer
	b.WriteString("RIFF")
	_ = binary.Write(&b, binary.LittleEndian, uint32(4+(8+16)+(8+4)+8+data.Len()))
	b.WriteString("WAVEfmt ")
	for _, v := range []any{uint32(16), uint16(1), uint16(1), uint32(48000), uint32(96000), uint16(2), bits} {
		_ = binary.Write(&b, binary.LittleEndian, v)
	}
	b.WriteString("LIST")
	_ = binary.Write(&b, binary.LittleEndian, uint32(4))
	b.WriteString("INFO")
	b.WriteString("data")
	_ = binary.Write(&b, binary.LittleEndian, uint32(data.Len()))
	b.Write(data.Bytes())
	return b.Bytes()
}

func sine(n int, amp float64) []int16 {
	out := make([]int16, n)
	for i := range out {
		out[i] = int16(math.Round(amp * math.Sin(2*math.Pi*3000*float64(i)/48000)))
	}
	return out
}

func wavSamples(t *testing.T, wav []byte) []int16 {
	t.Helper()
	start, end, ok := wavPCM16Data(wav)
	if !ok {
		t.Fatal("output is not a 16-bit PCM WAV")
	}
	out := make([]int16, (end-start)/2)
	for i := range out {
		out[i] = int16(binary.LittleEndian.Uint16(wav[start+2*i:]))
	}
	return out
}

func peak(s []int16) float64 {
	m := 0.0
	for _, v := range s {
		m = math.Max(m, math.Abs(float64(v)))
	}
	return m
}

var targetPeak = 32767 * math.Pow(10, normalizeTargetDBFS/20)

func TestNormalizeWAVRaisesQuietClipToTarget(t *testing.T) {
	in := testWAV(16, sine(48000, 2000))
	out, ok := normalizeWAV(in)
	if !ok {
		t.Fatal("quiet clip was not normalized")
	}
	if len(out) != len(in) || !bytes.Equal(out[:44], in[:44]) {
		t.Fatal("header or length changed")
	}
	if p := peak(wavSamples(t, out)); math.Abs(p-targetPeak) > 0.01*targetPeak {
		t.Fatalf("peak %.0f, want ~%.0f (-1 dBFS)", p, targetPeak)
	}
	if peak(wavSamples(t, in)) != 2000 {
		t.Fatal("input buffer was modified")
	}
}

func TestNormalizeWAVCapsGainForNearSilence(t *testing.T) {
	out, ok := normalizeWAV(testWAV(16, sine(48000, 20)))
	if !ok {
		t.Fatal("near-silent clip was not boosted at all")
	}
	want := 20 * math.Pow(10, normalizeMaxGainDB/20) // capped, not up to -1 dBFS
	if p := peak(wavSamples(t, out)); math.Abs(p-want) > 2 {
		t.Fatalf("peak %.0f, want %.0f (gain capped at %.0f dB)", p, want, normalizeMaxGainDB)
	}
}

// A click must neither block the boost of the call nor wrap around.
func TestNormalizeWAVIgnoresClickAndLimits(t *testing.T) {
	s := sine(48000, 2000)
	for i := 30000; i < 30020; i++ {
		s[i] = 30000
	}
	out, ok := normalizeWAV(testWAV(16, s))
	if !ok {
		t.Fatal("clip with click was not normalized")
	}
	got := wavSamples(t, out)
	if p := peak(got[:20000]); p < 0.9*targetPeak {
		t.Fatalf("call peak %.0f: the click blocked the boost", p)
	}
	for i := 30000; i < 30020; i++ {
		if got[i] < int16(targetPeak) {
			t.Fatalf("click sample %d = %d: limiter wrapped or dropped it", i, got[i])
		}
	}
}

func TestNormalizeWAVLeavesClipUnchanged(t *testing.T) {
	cases := map[string][]byte{
		"already loud": testWAV(16, sine(48000, 30000)),
		"silence":      testWAV(16, make([]int16, 48000)),
		"24-bit":       testWAV(24, sine(48000, 2000)),
		"not a wav":    []byte("RIFF0000WAVEfmt "),
	}
	for name, in := range cases {
		if out, ok := normalizeWAV(in); ok || out != nil {
			t.Errorf("%s: normalized, want unchanged", name)
		}
	}
}

// The player gets the normalized copy, ?raw=1 the clip as recorded, and the
// file on the card stays untouched.
func TestDetectionAudioServesNormalizedCopy(t *testing.T) {
	dir := t.TempDir()
	clip := filepath.Join(dir, "clip.wav")
	orig := testWAV(16, sine(48000, 2000))
	if err := os.WriteFile(clip, orig, 0o600); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(dir, "test.db")
	seed, err := birdnet.NewSQLiteStore(log.New(io.Discard, "", 0), dbPath)
	if err != nil {
		t.Fatal(err)
	}
	_ = seed.Write(birdnet.Detection{CommonName: "Amsel", ScientificName: "Turdus merula", Confidence: 0.9, Timestamp: time.Now().UTC(), AudioPath: clip})
	if err := seed.Close(); err != nil {
		t.Fatal(err)
	}
	repo, err := birdnet.NewSQLiteStore(log.New(io.Discard, "", 0), dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = repo.Close() })
	recent, err := repo.RecentDetections(1)
	if err != nil || len(recent) != 1 {
		t.Fatalf("seeded detection: %v %v", recent, err)
	}
	server := NewServer(config.NewStore(filepath.Join(dir, "config.json")), system.NewAdapterWithMode(log.New(io.Discard, "", 0), time.Unix(0, 0), "safe"), log.New(io.Discard, "", 0))
	server.SetDetectionStore(repo)
	ts := httptest.NewServer(server.Handler())
	defer ts.Close()

	get := func(query string, rangeHdr string) (*http.Response, []byte) {
		req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/detections/"+strconv.FormatInt(recent[0].ID, 10)+"/audio"+query, nil)
		if rangeHdr != "" {
			req.Header.Set("Range", rangeHdr)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		return resp, body
	}

	_, played := get("", "")
	if p := peak(wavSamples(t, played)); p < 0.99*targetPeak {
		t.Fatalf("played peak %.0f, want ~%.0f", p, targetPeak)
	}
	if _, raw := get("?raw=1", ""); !bytes.Equal(raw, orig) {
		t.Fatal("?raw=1 did not serve the clip as recorded")
	}
	if resp, part := get("", "bytes=100-199"); resp.StatusCode != http.StatusPartialContent || !bytes.Equal(part, played[100:200]) {
		t.Fatalf("range request: status %d, %d bytes", resp.StatusCode, len(part))
	}
	if onDisk, _ := os.ReadFile(clip); !bytes.Equal(onDisk, orig) {
		t.Fatal("clip on disk was modified")
	}
}
