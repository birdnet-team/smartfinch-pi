package web

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/birdnet-team/smartfinch-pi/internal/birdnet"
)

// F-65: GET /api/detections takes minConfidence, hasAudio and sort, alone,
// together and with the weather filter; total and the pages follow the
// filter, and invalid values answer 400.
func TestDetectionsListFilters(t *testing.T) {
	day := time.Date(2026, 6, 10, 0, 0, 0, 0, time.UTC)
	at := func(d, h int) time.Time { return day.Add(time.Duration(d*24+h) * time.Hour) }
	ts, _ := newWeatherTestServer(t,
		// Sunny day.
		birdnet.Detection{CommonName: "Amsel", ScientificName: "Turdus merula", Confidence: 0.95, Timestamp: at(0, 6), AudioPath: "/clips/1.wav"},
		birdnet.Detection{CommonName: "Amsel", ScientificName: "Turdus merula", Confidence: 0.70, Timestamp: at(0, 7)},
		birdnet.Detection{CommonName: "Kohlmeise", ScientificName: "Parus major", Confidence: 0.90, Timestamp: at(0, 8)},
		birdnet.Detection{CommonName: "Star", ScientificName: "Sturnus vulgaris", Confidence: 0.75, Timestamp: at(0, 9), AudioPath: "/clips/4.wav"},
		// Rainy day.
		birdnet.Detection{CommonName: "Amsel", ScientificName: "Turdus merula", Confidence: 0.99, Timestamp: at(1, 6), AudioPath: "/clips/5.wav"},
		birdnet.Detection{CommonName: "Star", ScientificName: "Sturnus vulgaris", Confidence: 0.60, Timestamp: at(1, 7)},
		// No weather entry.
		birdnet.Detection{CommonName: "Kohlmeise", ScientificName: "Parus major", Confidence: 0.80, Timestamp: at(2, 6), AudioPath: "/clips/7.wav"},
	)
	for date, cond := range map[string]string{"2026-06-10": "sunny", "2026-06-11": "rain"} {
		resp := doJSON(t, http.MethodPut, ts.URL+"/api/weather/"+date, map[string]any{"condition": cond}, nil, "")
		resp.Body.Close()
	}

	// ids are 1..7 in the order above.
	list := func(query string) (birdnet.Page, []int64) {
		t.Helper()
		resp, err := http.Get(ts.URL + "/api/detections?" + query)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			t.Fatalf("%s: status %d", query, resp.StatusCode)
		}
		page := decodeBody[birdnet.Page](t, resp)
		ids := []int64{}
		for _, d := range page.Items {
			ids = append(ids, d.ID)
		}
		return page, ids
	}
	sunnyRange := fmt.Sprintf("from=%d&to=%d", at(0, 0).Unix(), at(1, 0).Unix())

	for query, want := range map[string][]int64{
		"":                   {7, 6, 5, 4, 3, 2, 1},
		"sort=newest":        {7, 6, 5, 4, 3, 2, 1},
		"sort=oldest":        {1, 2, 3, 4, 5, 6, 7},
		"sort=confidence":    {5, 1, 3, 7, 4, 2, 6},
		"minConfidence=0.9":  {5, 3, 1},
		"minConfidence=0.75": {7, 5, 4, 3, 1}, // the bound is inclusive
		"minConfidence=0":    {7, 6, 5, 4, 3, 2, 1},
		"minConfidence=1":    {},
		"hasAudio=1":         {7, 5, 4, 1},
		"hasAudio=1&sort=confidence&minConfidence=0.9":       {5, 1},
		"species=Turdus+merula&sort=oldest&minConfidence=.9": {1, 5},
		sunnyRange + "&sort=confidence":                      {1, 3, 4, 2},
		sunnyRange + "&species=Sturnus+vulgaris&hasAudio=1":  {4},
		// With the weather filter (F-48).
		"weather=sunny":                         {4, 3, 2, 1},
		"weather=sunny&sort=confidence":         {1, 3, 4, 2},
		"weather=sunny&minConfidence=0.75":      {4, 3, 1},
		"weather=sunny,rain&hasAudio=1":         {5, 4, 1},
		"weather=rain&sort=oldest&hasAudio=1":   {5},
		"weather=rain&species=Sturnus+vulgaris": {6},
		"weather=sunny&minConfidence=0.9&hasAudio=1&sort=confidence&species=Turdus+merula&" + sunnyRange: {1},
		"weather=rain&" + sunnyRange: {},
	} {
		page, ids := list(query)
		if fmt.Sprint(ids) != fmt.Sprint(want) || page.Total != len(want) {
			t.Errorf("%q: ids %v total %d, want %v", query, ids, page.Total, want)
		}
	}

	// Pager: total stays the filtered count on every page, pages do not overlap.
	var paged []int64
	for offset := 0; offset < 6; offset += 2 {
		page, ids := list(fmt.Sprintf("minConfidence=0.75&sort=confidence&limit=2&offset=%d", offset))
		if page.Total != 5 || page.Limit != 2 || page.Offset != offset {
			t.Fatalf("offset %d: %+v", offset, page)
		}
		paged = append(paged, ids...)
	}
	if fmt.Sprint(paged) != fmt.Sprint([]int64{5, 1, 3, 7, 4}) {
		t.Fatalf("pages: %v", paged)
	}
	if page, ids := list("weather=sunny&sort=oldest&limit=3&offset=3"); page.Total != 4 || fmt.Sprint(ids) != "[4]" {
		t.Fatalf("last page with weather: %v, total %d", ids, page.Total)
	}

	for _, bad := range []string{
		"minConfidence=high", "minConfidence=1.01", "minConfidence=-0.1", "minConfidence=90", "minConfidence=NaN",
		"hasAudio=0", "hasAudio=true", "hasAudio=yes",
		"sort=Newest", "sort=random", "sort=confidence,oldest",
		// One invalid value fails the request, whatever else is valid.
		"sort=confidence&minConfidence=2", "weather=sunny&sort=best", "hasAudio=1&weather=lovely",
	} {
		resp, err := http.Get(ts.URL + "/api/detections?" + bad)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400", bad, resp.StatusCode)
		}
	}
}
