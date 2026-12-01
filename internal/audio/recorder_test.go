package audio

import (
	"context"
	"reflect"
	"testing"
)

func TestArecordArgs(t *testing.T) {
	cases := []struct {
		name     string
		sourceID string
		outPath  string
		seconds  int
		want     []string
	}{
		{
			name:     "hw device goes through the plug plugin",
			sourceID: "hw:1,0",
			outPath:  "/run/smartfinch/chunk.wav",
			seconds:  9,
			want:     []string{"-q", "-D", "plughw:1,0", "-f", "S16_LE", "-r", "48000", "-c", "1", "-t", "wav", "-d", "9", "/run/smartfinch/chunk.wav"},
		},
		{
			name:     "other device names stay as they are",
			sourceID: "default",
			outPath:  "chunk.wav",
			seconds:  3,
			want:     []string{"-q", "-D", "default", "-f", "S16_LE", "-r", "48000", "-c", "1", "-t", "wav", "-d", "3", "chunk.wav"},
		},
		{
			name:     "raw output and at least one second",
			sourceID: "plughw:2,0",
			outPath:  "chunk.RAW",
			seconds:  0,
			want:     []string{"-q", "-D", "plughw:2,0", "-f", "S16_LE", "-r", "48000", "-c", "1", "-t", "raw", "-d", "1", "chunk.RAW"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := arecordArgs(tc.sourceID, tc.outPath, tc.seconds)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("args = %q, want %q", got, tc.want)
			}
		})
	}
}

// An empty source must fail before arecord is started.
func TestALSARecorderRejectsEmptySource(t *testing.T) {
	if err := (&ALSARecorder{}).Record(context.Background(), "  ", "chunk.wav", 3); err == nil {
		t.Fatal("expected an error for an empty source ID")
	}
}
