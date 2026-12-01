package birdnet

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/go-audio/audio"
	"github.com/go-audio/wav"
)

// birdnetSampleRate is the model's required sample rate (also the capture rate).
const birdnetSampleRate = 48000

// readAudioSamples decodes a WAV or raw PCM file into mono float64 samples in
// [-1,1] and returns the samples and sample rate. Shared by the in-process
// TFLite runner (cgo) and the segment extractor.
func readAudioSamples(path string) ([]float64, int, error) {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".wav", ".wave":
		f, err := os.Open(path)
		if err != nil {
			return nil, 0, err
		}
		defer f.Close()

		dec := wav.NewDecoder(f)
		if !dec.IsValidFile() {
			return nil, 0, fmt.Errorf("invalid wav file or unsupported format")
		}
		buf, err := dec.FullPCMBuffer()
		if err != nil {
			return nil, 0, fmt.Errorf("read wav PCM: %w", err)
		}
		return intBufferToMonoFloat64(buf)
	case ".raw", ".pcm":
		return readRawPCM(path, birdnetSampleRate, 1, 16)
	default:
		return nil, 0, fmt.Errorf("unsupported audio format: %s", ext)
	}
}

func intBufferToMonoFloat64(buf *audio.IntBuffer) ([]float64, int, error) {
	if buf == nil || buf.Format == nil {
		return nil, 0, fmt.Errorf("invalid audio buffer")
	}
	nch := buf.Format.NumChannels
	if nch < 1 {
		return nil, 0, fmt.Errorf("invalid channel count %d", nch)
	}
	maxInt := float64(int64(1) << (buf.SourceBitDepth - 1))
	if maxInt <= 0 {
		maxInt = 32768
	}
	samples := make([]float64, 0, len(buf.Data)/int(nch))
	for i := 0; i+int(nch)-1 < len(buf.Data); i += int(nch) {
		var v float64
		for c := 0; c < int(nch); c++ {
			v += float64(buf.Data[i+c])
		}
		v /= float64(nch)
		samples = append(samples, v/maxInt)
	}
	return samples, buf.Format.SampleRate, nil
}

func readRawPCM(path string, sampleRate, channels, bitDepth int) ([]float64, int, error) {
	if channels < 1 {
		return nil, 0, fmt.Errorf("invalid raw PCM channel count %d", channels)
	}
	if bitDepth != 16 {
		return nil, 0, fmt.Errorf("unsupported raw PCM bit depth: %d", bitDepth)
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, 0, err
	}
	defer file.Close()

	stat, err := file.Stat()
	if err != nil {
		return nil, 0, err
	}
	if stat.Size() == 0 {
		return nil, 0, fmt.Errorf("raw PCM file is empty")
	}

	reader := bufio.NewReader(file)
	raw := make([]byte, stat.Size())
	if _, err := io.ReadFull(reader, raw); err != nil {
		return nil, 0, fmt.Errorf("read raw PCM: %w", err)
	}
	if len(raw)%2 != 0 {
		raw = raw[:len(raw)-1]
	}

	frames := len(raw) / 2
	samples := make([]float64, 0, frames/channels)
	maxInt := float64(1 << 15)
	for i := 0; i+1 < len(raw); i += 2 {
		val := int16(binary.LittleEndian.Uint16(raw[i : i+2]))
		samples = append(samples, float64(val)/maxInt)
	}
	if channels == 1 {
		return samples, sampleRate, nil
	}

	if len(samples)%channels != 0 {
		samples = samples[:len(samples)/channels*channels]
	}
	mono := make([]float64, 0, len(samples)/channels)
	for i := 0; i < len(samples); i += channels {
		var sum float64
		for c := 0; c < channels; c++ {
			sum += samples[i+c]
		}
		mono = append(mono, sum/float64(channels))
	}
	return mono, sampleRate, nil
}

// resampleLinear linearly resamples mono float64 samples from srcRate to dstRate.
func resampleLinear(samples []float64, srcRate, dstRate int) []float64 {
	if srcRate == dstRate || len(samples) == 0 {
		return samples
	}
	ratio := float64(dstRate) / float64(srcRate)
	outLen := int(math.Round(float64(len(samples)) * ratio))
	if outLen < 1 {
		outLen = 1
	}
	out := make([]float64, outLen)
	for i := 0; i < outLen; i++ {
		pos := float64(i) / ratio
		idx := int(math.Floor(pos))
		if idx < 0 {
			idx = 0
		}
		if idx >= len(samples)-1 {
			out[i] = samples[len(samples)-1]
			continue
		}
		frac := pos - float64(idx)
		out[i] = samples[idx]*(1-frac) + samples[idx+1]*frac
	}
	return out
}
