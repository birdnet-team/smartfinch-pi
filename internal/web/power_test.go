package web

import (
	"encoding/json"
	"net/http"
	"testing"
)

// F-40: reboot and shutdown answer 202 before the station goes offline; in
// safe mode the response says the action was only simulated.
func TestSystemPowerSafeModeIsSimulated(t *testing.T) {
	ts := newTimeTestServer(t)

	for _, action := range []string{"reboot", "shutdown"} {
		resp := doJSON(t, http.MethodPost, ts.URL+"/api/system/"+action, map[string]any{}, nil, "")
		var body struct {
			Action    string `json:"action"`
			Simulated bool   `json:"simulated"`
		}
		err := json.NewDecoder(resp.Body).Decode(&body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusAccepted {
			t.Fatalf("%s: status %d, want 202", action, resp.StatusCode)
		}
		if err != nil {
			t.Fatalf("%s: decode: %v", action, err)
		}
		if body.Action != action || !body.Simulated {
			t.Fatalf("%s: unexpected body %+v", action, body)
		}
	}
}

func TestSystemIdentifySafeModeIsSimulated(t *testing.T) {
	ts := newTimeTestServer(t)

	resp := doJSON(t, http.MethodPost, ts.URL+"/api/system/identify", map[string]any{}, nil, "")
	var body struct {
		Seconds   int  `json:"seconds"`
		Simulated bool `json:"simulated"`
	}
	err := json.NewDecoder(resp.Body).Decode(&body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d, want 200", resp.StatusCode)
	}
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Seconds != 30 || !body.Simulated {
		t.Fatalf("unexpected body %+v", body)
	}
}

// Power actions are state-changing: a cross-origin browser POST is refused
// even without a settings password (the default).
func TestSystemPowerRejectsCrossOrigin(t *testing.T) {
	ts := newTimeTestServer(t)

	req, err := http.NewRequest(http.MethodPost, ts.URL+"/api/system/reboot", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-origin reboot: status %d, want 403", resp.StatusCode)
	}
}
