package web

import (
	"sync"

	"github.com/birdnet-team/smartfinch-pi/internal/birdnet"
)

// Detection event broadcast (F-33 live updates).
//
// The BirdNET manager calls PublishDetection for every new detection (wired
// in main.go via SetDetectionListener); every open /events stream holds a
// subscription. Slow or stalled clients never block the worker: their channel
// send is dropped (the client still self-heals, because the UI refreshes its
// list from the API after each event).

type detectionHub struct {
	mu   sync.Mutex
	subs map[chan birdnet.Detection]struct{}
}

func newDetectionHub() *detectionHub {
	return &detectionHub{subs: make(map[chan birdnet.Detection]struct{})}
}

// subscribe registers a new listener channel and returns it along with an
// unsubscribe function. The channel is buffered; publish drops when full.
func (hub *detectionHub) subscribe() (chan birdnet.Detection, func()) {
	ch := make(chan birdnet.Detection, 8)
	hub.mu.Lock()
	hub.subs[ch] = struct{}{}
	hub.mu.Unlock()
	return ch, func() {
		hub.mu.Lock()
		delete(hub.subs, ch)
		hub.mu.Unlock()
	}
}

func (hub *detectionHub) publish(d birdnet.Detection) {
	hub.mu.Lock()
	defer hub.mu.Unlock()
	for ch := range hub.subs {
		select {
		case ch <- d:
		default:
			// Slow consumer: drop rather than block the worker (§2.3
			// architecture.md — nothing may stall the pipeline).
		}
	}
}

// PublishDetection broadcasts a new detection to all connected event streams.
// Wired as the BirdNET manager's detection listener; safe from any goroutine.
func (s *Server) PublishDetection(d birdnet.Detection) {
	// HasAudio is derived at read time everywhere else; derive it here too so
	// the SSE payload matches the REST shape.
	d.HasAudio = d.AudioPath != ""
	d.Group = birdnet.ClassifyTaxon(d.ScientificName)
	s.detectionHub.publish(d)
}
