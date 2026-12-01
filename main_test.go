package main

import (
	"io"
	"log"
	"net"
	"reflect"
	"testing"
)

func TestListenAddrsSplitsList(t *testing.T) {
	got := listenAddrs(" :80, :8080 ,,")
	if want := []string{":80", ":8080"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("listenAddrs = %q, want %q", got, want)
	}
}

func TestPreferredURLPortPicksPort80(t *testing.T) {
	for _, c := range []struct {
		ports []int
		want  int
	}{
		{[]int{8080, 80}, 80},
		{[]int{8080}, 8080},
		{[]int{9000, 8080}, 9000},
		{nil, 0},
	} {
		if got := preferredURLPort(c.ports); got != c.want {
			t.Errorf("preferredURLPort(%v) = %d, want %d", c.ports, got, c.want)
		}
	}
}

// A port that cannot be opened (here: already in use) must not take the
// others down.
func TestOpenListenersSkipsFailingAddress(t *testing.T) {
	busy, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()

	listeners, port := openListeners([]string{busy.Addr().String(), "127.0.0.1:0"}, log.New(io.Discard, "", 0))
	defer func() {
		for _, ln := range listeners {
			ln.Close()
		}
	}()
	if len(listeners) != 1 {
		t.Fatalf("got %d listeners, want 1", len(listeners))
	}
	if want := listeners[0].Addr().(*net.TCPAddr).Port; port != want {
		t.Fatalf("URL port %d, want %d", port, want)
	}
}
