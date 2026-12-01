package audio

import (
	"io"
	"log"
	"testing"
)

func TestParseALSACards(t *testing.T) {
	input := `
 0 [bcm2835headpho]: bcm2835_headpho - bcm2835 Headphones
                      bcm2835 Headphones
 1 [Device         ]: USB-Audio - USB PnP Sound Device
                      C-Media Electronics Inc. USB PnP Sound Device at usb-0000:01:00.0-1, full speed
`
	sources := parseALSACards(input)
	if len(sources) != 1 {
		t.Fatalf("expected 1 USB source, got %d", len(sources))
	}
	src := sources[0]
	if src.Name() != "USB PnP Sound Device" {
		t.Fatalf("unexpected source name: %q", src.Name())
	}
	if src.Device() != "hw:1,0" {
		t.Fatalf("unexpected source device: %q", src.Device())
	}
	if src.Type() != "usb" {
		t.Fatalf("unexpected source type: %q", src.Type())
	}
	if !src.Available() {
		t.Fatal("expected source to be available")
	}
}

func TestScanALSACards(t *testing.T) {
	originalRead := readALSACardsFile
	t.Cleanup(func() { readALSACardsFile = originalRead })
	readALSACardsFile = func(path string) ([]byte, error) {
		return []byte(`
 0 [Device         ]: USB-Audio - USB Microphone
`), nil
	}
	sources, err := scanALSACards()
	if err != nil {
		t.Fatalf("scan ALSA cards: %v", err)
	}
	if len(sources) != 1 {
		t.Fatalf("expected 1 source, got %d", len(sources))
	}
	if sources[0].Name() != "USB Microphone" {
		t.Fatalf("unexpected source name: %q", sources[0].Name())
	}
}

func TestManagerScanDevicesSetsActiveSource(t *testing.T) {
	originalRead := readALSACardsFile
	t.Cleanup(func() { readALSACardsFile = originalRead })
	readALSACardsFile = func(path string) ([]byte, error) {
		return []byte(`
 1 [Device         ]: USB-Audio - USB Mic
`), nil
	}

	m := &Manager{
		logger: log.New(io.Discard, "", 0),
		stopCh: make(chan struct{}),
	}

	m.scanDevices()
	status := m.Status()
	if !status.HasMicrophone {
		t.Fatal("expected hasMicrophone=true")
	}
	if status.ActiveSource == nil {
		t.Fatal("expected an active source")
	}
	if status.ActiveSource.Device != "hw:1,0" {
		t.Fatalf("unexpected active source device: %q", status.ActiveSource.Device)
	}
}
