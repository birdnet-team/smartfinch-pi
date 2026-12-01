package web

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/birdnet-team/smartfinch-pi/internal/birdnet"
	"github.com/birdnet-team/smartfinch-pi/internal/config"
	"github.com/birdnet-team/smartfinch-pi/internal/system"
)

// speciesListsEnv is a test server for the species lists (F-26) with a
// config store, a never-started manager and a SQLite store.
type speciesListsEnv struct {
	ts      *httptest.Server
	store   *config.Store
	manager *birdnet.Manager
	repo    *birdnet.SQLiteStore
	dir     string
}

// writeSpeciesLabels writes de.txt and en_us.txt like the S4 catalog tests.
func writeSpeciesLabels(t *testing.T, dir string) {
	t.Helper()
	de := "Turdus merula_Amsel\nParus major_Kohlmeise\nCyanistes caeruleus_Blaumeise\nLuscinia svecica_Blaukehlchen\n" +
		"Erithacus rubecula_Rotkehlchen\nCanis lupus_Wolf\nHuman vocal_Menschliche Stimme\nEngine_Motor\n"
	en := "Turdus merula_Eurasian Blackbird\nParus major_Great Tit\nCyanistes caeruleus_Eurasian Blue Tit\nLuscinia svecica_Bluethroat\n" +
		"Erithacus rubecula_European Robin\nCanis lupus_Gray Wolf\nHuman vocal_Human vocal\nEngine_Engine\n"
	for name, body := range map[string]string{"de.txt": de, "en_us.txt": en} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func newSpeciesListsEnv(t *testing.T, labels bool, stored ...birdnet.Detection) *speciesListsEnv {
	t.Helper()
	dir := t.TempDir()
	store := config.NewStore(filepath.Join(dir, "config.json"))
	adapter := system.NewAdapterWithMode(log.New(io.Discard, "", 0), time.Unix(0, 0), "safe")
	manager := birdnet.NewManager(log.New(io.Discard, "", 0), "safe", nil, nil, nil, nil) // never started
	server := NewServerWithBirdNET(store, adapter, log.New(io.Discard, "", 0), manager)
	if labels {
		labelDir := filepath.Join(dir, "labels")
		if err := os.MkdirAll(labelDir, 0o755); err != nil {
			t.Fatal(err)
		}
		writeSpeciesLabels(t, labelDir)
		server.SetSpeciesNames(birdnet.NewSpeciesNames(labelDir, log.New(io.Discard, "", 0)))
	}
	dbPath := filepath.Join(dir, "test.db")
	seed, err := birdnet.NewSQLiteStore(log.New(io.Discard, "", 0), dbPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range stored {
		_ = seed.Write(d)
	}
	if err := seed.Close(); err != nil {
		t.Fatal(err)
	}
	repo, err := birdnet.NewSQLiteStore(log.New(io.Discard, "", 0), dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = repo.Close() })
	server.SetDetectionStore(repo)
	ts := httptest.NewServer(server.Handler())
	t.Cleanup(ts.Close)
	return &speciesListsEnv{ts: ts, store: store, manager: manager, repo: repo, dir: dir}
}

// call sends a JSON request and decodes the JSON answer (nil body = none).
func (e *speciesListsEnv) call(t *testing.T, method, path string, body any) (int, map[string]any) {
	t.Helper()
	resp := doJSON(t, method, e.ts.URL+path, body, nil, "")
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	out := map[string]any{}
	if len(raw) > 0 && strings.HasPrefix(resp.Header.Get("Content-Type"), "application/json") {
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatalf("%s %s: decode %q: %v", method, path, raw, err)
		}
	}
	return resp.StatusCode, out
}

func (e *speciesListsEnv) expectCode(t *testing.T, method, path string, body any, status int, code string) map[string]any {
	t.Helper()
	got, out := e.call(t, method, path, body)
	if got != status || out["code"] != code {
		t.Fatalf("%s %s: status %d code %v, want %d %q (%v)", method, path, got, out["code"], status, code, out)
	}
	return out
}

func (e *speciesListsEnv) expectOK(t *testing.T, method, path string, body any) map[string]any {
	t.Helper()
	got, out := e.call(t, method, path, body)
	if got != http.StatusOK {
		t.Fatalf("%s %s: status %d, want 200 (%v)", method, path, got, out)
	}
	return out
}

func (e *speciesListsEnv) lists(t *testing.T) config.SpeciesLists {
	t.Helper()
	cfg, err := e.store.Load()
	if err != nil {
		t.Fatal(err)
	}
	return cfg.Runtime.SpeciesLists
}

func entryNames(v any) []string {
	var out []string
	items, _ := v.([]any)
	for _, it := range items {
		m, _ := it.(map[string]any)
		out = append(out, fmt.Sprint(m["scientificName"]))
	}
	return out
}

func storedBirds(now time.Time) []birdnet.Detection {
	return []birdnet.Detection{
		{CommonName: "Amsel", ScientificName: "Turdus merula", Confidence: 0.9, Timestamp: now.Add(-3 * time.Minute)},
		{CommonName: "Amsel", ScientificName: "Turdus merula", Confidence: 0.8, Timestamp: now.Add(-2 * time.Minute)},
		{CommonName: "Kohlmeise", ScientificName: "Parus major", Confidence: 0.85, Timestamp: now.Add(-time.Minute)},
	}
}

// 1: no lists yet.
func TestSpeciesListsGetDefaults(t *testing.T) {
	for _, labels := range []bool{false, true} {
		env := newSpeciesListsEnv(t, labels)
		out := env.expectOK(t, http.MethodGet, "/api/species-lists", nil)
		if out["mode"] != "all" || out["maxEntries"] != float64(1000) || out["labelsAvailable"] != labels {
			t.Fatalf("labels %v: payload = %v", labels, out)
		}
		for _, key := range []string{"allow", "block", "candidates", "blockCandidates"} {
			if items, ok := out[key].([]any); !ok || len(items) != 0 {
				t.Fatalf("labels %v: %s = %v, want []", labels, key, out[key])
			}
		}
	}
}

// 2–5: one entry per PUT; validation.
func TestSpeciesListEntryPut(t *testing.T) {
	env := newSpeciesListsEnv(t, false)
	out := env.expectOK(t, http.MethodPut, "/api/species-lists/block/Parus%20major", map[string]any{"source": "detection"})
	if out["changed"] != true || out["blockCount"] != float64(1) || out["mode"] != "all" {
		t.Fatalf("first PUT = %v", out)
	}
	l := env.lists(t)
	if len(l.Block) != 1 || l.Block[0].ScientificName != "Parus major" || l.Block[0].Source != config.SpeciesSourceDetection {
		t.Fatalf("block = %+v", l.Block)
	}
	added := l.Block[0].AddedAt
	out = env.expectOK(t, http.MethodPut, "/api/species-lists/block/Parus%20major", map[string]any{})
	if out["changed"] != false {
		t.Fatalf("second PUT = %v, want changed false", out)
	}
	if got := env.lists(t).Block[0].AddedAt; !got.Equal(added) {
		t.Fatalf("addedAt changed: %v → %v", added, got)
	}

	env.expectCode(t, http.MethodPut, "/api/species-lists/foo/Parus%20major", map[string]any{}, http.StatusNotFound, "unknown_list")
	env.expectCode(t, http.MethodPut, "/api/species-lists/block/a%7Cb", map[string]any{}, http.StatusBadRequest, "invalid_species")
	env.expectCode(t, http.MethodPut, "/api/species-lists/block/Pica%20pica", map[string]any{"source": "import"}, http.StatusBadRequest, "invalid_source")

	withLabels := newSpeciesListsEnv(t, true)
	out = withLabels.expectCode(t, http.MethodPut, "/api/species-lists/allow/Gibtsnicht", map[string]any{}, http.StatusBadRequest, "unknown_species")
	if out["species"] != "Gibtsnicht" {
		t.Fatalf("species = %v", out["species"])
	}
	withLabels.expectCode(t, http.MethodPut, "/api/species-lists/block/Human%20vocal", map[string]any{}, http.StatusBadRequest, "never_stored")
	// A folded scientific name is stored canonically.
	withLabels.expectOK(t, http.MethodPut, "/api/species-lists/allow/turdus%20MERULA", nil)
	if l := withLabels.lists(t); len(l.Allow) != 1 || l.Allow[0].ScientificName != "Turdus merula" || l.Allow[0].Source != config.SpeciesSourceManual {
		t.Fatalf("allow = %+v", l.Allow)
	}
}

// 6–8: allowlist mode needs entries.
func TestSpeciesListsAllowlistNeedsEntries(t *testing.T) {
	env := newSpeciesListsEnv(t, false)
	env.expectCode(t, http.MethodPost, "/api/species-lists", map[string]any{"mode": "allowlist"}, http.StatusBadRequest, "allowlist_empty")
	if l := env.lists(t); l.Mode != "all" || len(l.Allow) != 0 {
		t.Fatalf("config changed: %+v", l)
	}
	out := env.expectOK(t, http.MethodPost, "/api/species-lists", map[string]any{"mode": "allowlist", "allow": []string{"Turdus merula"}})
	if out["mode"] != "allowlist" || fmt.Sprint(entryNames(out["allow"])) != "[Turdus merula]" {
		t.Fatalf("POST answer = %v", out)
	}
	if _, ok := out["wouldHide"]; !ok {
		t.Fatalf("POST answer is not the GET payload: %v", out)
	}
	env.expectCode(t, http.MethodDelete, "/api/species-lists/allow/Turdus%20merula", nil, http.StatusBadRequest, "allowlist_empty")
	env.expectCode(t, http.MethodPost, "/api/species-lists", map[string]any{"allow": []string{}}, http.StatusBadRequest, "allowlist_empty")
	env.expectOK(t, http.MethodPost, "/api/species-lists", map[string]any{"mode": "all"})
	if out := env.expectOK(t, http.MethodDelete, "/api/species-lists/allow/Turdus%20merula", nil); out["changed"] != true || out["allowCount"] != float64(0) {
		t.Fatalf("DELETE = %v", out)
	}
	if out := env.expectOK(t, http.MethodDelete, "/api/species-lists/allow/Turdus%20merula", nil); out["changed"] != false {
		t.Fatalf("second DELETE = %v, want changed false", out)
	}
	env.expectCode(t, http.MethodDelete, "/api/species-lists/allow/a_b", nil, http.StatusBadRequest, "invalid_species")
}

// 9–12: merge, replace, limits, request checks.
func TestSpeciesListsUpdateMergeAndReplace(t *testing.T) {
	env := newSpeciesListsEnv(t, false)
	env.expectOK(t, http.MethodPost, "/api/species-lists", map[string]any{"allow": []string{"Turdus merula", "Erithacus rubecula"}})
	first := env.lists(t).Allow
	time.Sleep(10 * time.Millisecond)

	env.expectOK(t, http.MethodPost, "/api/species-lists", map[string]any{"allow": []string{"Parus major", "Parus major"}, "merge": true, "source": "import"})
	l := env.lists(t)
	if len(l.Allow) != 3 || !l.Allow[0].AddedAt.Equal(first[0].AddedAt) || l.Allow[2].ScientificName != "Parus major" || l.Allow[2].Source != "import" {
		t.Fatalf("merge = %+v", l.Allow)
	}

	env.expectOK(t, http.MethodPost, "/api/species-lists", map[string]any{"allow": []string{"Erithacus rubecula", "Pica pica"}})
	l = env.lists(t)
	if len(l.Allow) != 2 || l.Allow[0].ScientificName != "Erithacus rubecula" || !l.Allow[0].AddedAt.Equal(first[1].AddedAt) || l.Allow[1].ScientificName != "Pica pica" {
		t.Fatalf("replace = %+v", l.Allow)
	}

	many := make([]string, config.MaxSpeciesListEntries+1)
	for i := range many {
		many[i] = fmt.Sprintf("Species %04d", i)
	}
	env.expectCode(t, http.MethodPost, "/api/species-lists", map[string]any{"block": many}, http.StatusBadRequest, "too_many")
	env.expectOK(t, http.MethodPost, "/api/species-lists", map[string]any{"block": many[:config.MaxSpeciesListEntries]})
	env.expectCode(t, http.MethodPut, "/api/species-lists/block/Strix%20aluco", nil, http.StatusBadRequest, "too_many")
	env.expectCode(t, http.MethodPost, "/api/species-lists", map[string]any{"block": []string{"Strix aluco"}, "merge": true}, http.StatusBadRequest, "too_many")

	env.expectCode(t, http.MethodPost, "/api/species-lists", map[string]any{}, http.StatusBadRequest, "invalid_request")
	env.expectCode(t, http.MethodPost, "/api/species-lists", map[string]any{"source": "detection", "block": []string{"Parus major"}}, http.StatusBadRequest, "invalid_source")
	env.expectCode(t, http.MethodPost, "/api/species-lists", map[string]any{"mode": "whitelist"}, http.StatusBadRequest, "invalid_mode")
	out := env.expectCode(t, http.MethodPost, "/api/species-lists", map[string]any{"block": []string{"ok name", "bad|name"}}, http.StatusBadRequest, "invalid_species")
	if out["species"] != "bad|name" {
		t.Fatalf("species = %v", out["species"])
	}
	if got, _ := env.call(t, http.MethodPost, "/api/species-lists", map[string]any{"unknown": true}); got != http.StatusBadRequest {
		t.Fatalf("unknown field: status %d, want 400", got)
	}
}

// 13: blocking hides stored detections; unblocking shows them again.
func TestSpeciesListsHideStoredDetections(t *testing.T) {
	env := newSpeciesListsEnv(t, false, storedBirds(time.Now().UTC())...)
	env.expectOK(t, http.MethodPut, "/api/species-lists/block/Parus%20major", nil)

	var page birdnet.Page
	getJSON(t, env.ts.URL+"/api/detections", &page)
	for _, d := range page.Items {
		if d.ScientificName == "Parus major" {
			t.Fatalf("blocked great tit listed: %+v", page.Items)
		}
	}
	if len(page.Items) != 2 {
		t.Fatalf("detections = %d, want the two blackbirds", len(page.Items))
	}
	out := env.expectCode(t, http.MethodGet, "/api/species/Parus%20major", nil, http.StatusNotFound, "species_hidden")
	if out["reason"] != "blocked" {
		t.Fatalf("reason = %v", out["reason"])
	}
	// A species that is not stored at all stays a plain 404.
	if got, out := env.call(t, http.MethodGet, "/api/species/Pica%20pica", nil); got != http.StatusNotFound || out["code"] != nil {
		t.Fatalf("unknown species: %d %v", got, out)
	}
	payload := env.expectOK(t, http.MethodGet, "/api/species-lists", nil)
	if h, _ := payload["hidden"].(map[string]any); h["detections"] != float64(1) || h["species"] != float64(1) {
		t.Fatalf("hidden = %v", payload["hidden"])
	}
	block, _ := payload["block"].([]any)
	if entry, _ := block[0].(map[string]any); entry["stored"] != float64(1) || entry["commonName"] != "Kohlmeise" {
		t.Fatalf("block entry = %v", block)
	}
	if fmt.Sprint(entryNames(payload["candidates"])) != "[Turdus merula]" {
		t.Fatalf("candidates = %v", payload["candidates"])
	}
	if w, _ := payload["wouldHide"].(map[string]any); w["detections"] != float64(1) {
		t.Fatalf("wouldHide = %v (empty allow list: only the block counts)", payload["wouldHide"])
	}

	env.expectOK(t, http.MethodDelete, "/api/species-lists/block/Parus%20major", nil)
	env.expectOK(t, http.MethodGet, "/api/species/Parus%20major", nil)

	// Allowlist mode: species not on the list are "not_allowed".
	env.expectOK(t, http.MethodPost, "/api/species-lists", map[string]any{"mode": "allowlist", "allow": []string{"Turdus merula"}})
	out = env.expectCode(t, http.MethodGet, "/api/species/Parus%20major", nil, http.StatusNotFound, "species_hidden")
	if out["reason"] != "not_allowed" {
		t.Fatalf("reason = %v", out["reason"])
	}
}

// 14: deleting hidden detections removes rows and clips.
func TestSpeciesListsDeleteHidden(t *testing.T) {
	now := time.Now().UTC()
	dir := t.TempDir()
	clip := filepath.Join(dir, "kohlmeise.wav")
	if err := os.WriteFile(clip, []byte("RIFF"), 0o644); err != nil {
		t.Fatal(err)
	}
	stored := storedBirds(now)
	stored[2].AudioPath = clip
	env := newSpeciesListsEnv(t, false, stored...)

	if out := env.expectOK(t, http.MethodDelete, "/api/species-lists/hidden", nil); out["deleted"] != float64(0) {
		t.Fatalf("without lists: %v", out)
	}
	env.expectOK(t, http.MethodPut, "/api/species-lists/block/Parus%20major", nil)
	if out := env.expectOK(t, http.MethodDelete, "/api/species-lists/hidden", nil); out["deleted"] != float64(1) {
		t.Fatalf("deleted = %v, want 1", out)
	}
	if _, err := os.Stat(clip); !os.IsNotExist(err) {
		t.Fatalf("clip still there: %v", err)
	}
	species, err := env.repo.StoredSpecies()
	if err != nil {
		t.Fatal(err)
	}
	for _, sp := range species {
		if sp.ScientificName == "Parus major" {
			t.Fatalf("great tit still stored: %+v", species)
		}
	}
}

// 15: export as a BirdNET species list.
func TestSpeciesListsExport(t *testing.T) {
	env := newSpeciesListsEnv(t, true)
	env.expectOK(t, http.MethodPost, "/api/species-lists", map[string]any{"block": []string{"Turdus merula", "Parus major"}})
	resp, err := http.Get(env.ts.URL + "/api/species-lists/export?list=block")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "text/plain; charset=utf-8" ||
		resp.Header.Get("Content-Disposition") != `attachment; filename="smartfinch-species-block.txt"` {
		t.Fatalf("status %d, headers %v", resp.StatusCode, resp.Header)
	}
	lines := strings.Split(strings.TrimSuffix(string(body), "\n"), "\n")
	if len(lines) != 5 || !strings.HasPrefix(lines[0], "# ") || !strings.HasPrefix(lines[1], "# ") || !strings.HasPrefix(lines[2], "# Exported ") ||
		lines[3] != "Parus major_Great Tit" || lines[4] != "Turdus merula_Eurasian Blackbird" {
		t.Fatalf("export = %q", body)
	}
	env.expectCode(t, http.MethodGet, "/api/species-lists/export?list=foo", nil, http.StatusBadRequest, "invalid_list")

	// Without labels the scientific name stands in for the common name.
	bare := newSpeciesListsEnv(t, false)
	bare.expectOK(t, http.MethodPut, "/api/species-lists/allow/Turdus%20merula", nil)
	resp, err = http.Get(bare.ts.URL + "/api/species-lists/export?list=allow")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ = io.ReadAll(resp.Body)
	if !strings.HasSuffix(string(body), "\nTurdus merula_Turdus merula\n") {
		t.Fatalf("export without labels = %q", body)
	}
}

// 16: catalog search.
func TestSpeciesCatalog(t *testing.T) {
	newSpeciesListsEnv(t, false).expectCode(t, http.MethodGet, "/api/species-lists/catalog?q=blau", nil, http.StatusServiceUnavailable, "labels_unavailable")

	env := newSpeciesListsEnv(t, true)
	env.expectOK(t, http.MethodPut, "/api/species-lists/block/Cyanistes%20caeruleus", nil)
	out := env.expectOK(t, http.MethodGet, "/api/species-lists/catalog?q=blau", nil)
	if fmt.Sprint(entryNames(out["species"])) != "[Luscinia svecica Cyanistes caeruleus]" {
		t.Fatalf("q=blau = %v", out["species"])
	}
	items := out["species"].([]any)
	first, second := items[0].(map[string]any), items[1].(map[string]any)
	if first["commonName"] != "Blaukehlchen" || first["group"] != "bird" || first["blocked"] != false || second["blocked"] != true {
		t.Fatalf("entries = %v", items)
	}
	if out := env.expectOK(t, http.MethodGet, "/api/species-lists/catalog?q=blau&limit=0", nil); len(out["species"].([]any)) != 1 {
		t.Fatalf("limit=0 = %v, want 1 entry", out["species"])
	}
	if out := env.expectOK(t, http.MethodGet, "/api/species-lists/catalog?q=blau&limit=999", nil); len(out["species"].([]any)) != 2 {
		t.Fatalf("limit=999 = %v", out["species"])
	}
	if out := env.expectOK(t, http.MethodGet, "/api/species-lists/catalog?q=a", nil); len(out["species"].([]any)) != 0 {
		t.Fatalf("q=a = %v, want []", out["species"])
	}
	if out := env.expectOK(t, http.MethodGet, "/api/species-lists/catalog?q=wolf", nil); len(out["species"].([]any)) != 0 {
		t.Fatalf("q=wolf with mammals off = %v, want []", out["species"])
	}
}

// 17: import check.
func TestSpeciesResolve(t *testing.T) {
	env := newSpeciesListsEnv(t, true)
	text := "FEFF# Liste\n\nTurdus merula_Eurasian Blackbird\nparus major\nAmsel\nBlaumeise;Cyanistes caeruleus\nRotkehlchen\tErithacus rubecula\nGibtsnicht\nCanis lupus_Gray Wolf\nHuman vocal\n"
	out := env.expectOK(t, http.MethodPost, "/api/species-lists/resolve", map[string]any{"text": text})
	if got := fmt.Sprint(entryNames(out["species"])); got != "[Turdus merula Parus major Cyanistes caeruleus Erithacus rubecula]" {
		t.Fatalf("species = %v", got)
	}
	reasons := map[string]string{}
	for _, it := range out["ignored"].([]any) {
		m := it.(map[string]any)
		reasons[fmt.Sprint(m["input"])] = fmt.Sprint(m["reason"])
	}
	if reasons["Amsel"] != "duplicate" || reasons["Canis lupus_Gray Wolf"] != "group_off" || reasons["Human vocal"] != "never_stored" || len(reasons) != 3 {
		t.Fatalf("ignored = %v", out["ignored"])
	}
	if unknown := out["unknown"].([]any); len(unknown) != 1 || unknown[0].(map[string]any)["line"] != float64(8) {
		t.Fatalf("unknown = %v", out["unknown"])
	}
	if out["labelsAvailable"] != true {
		t.Fatalf("labelsAvailable = %v", out["labelsAvailable"])
	}

	env.expectCode(t, http.MethodPost, "/api/species-lists/resolve", map[string]any{"text": strings.Repeat("x", 64<<10+1)}, http.StatusBadRequest, "too_large")
	var many strings.Builder
	for i := 0; i <= config.MaxSpeciesListEntries; i++ {
		fmt.Fprintf(&many, "Species %04d\n", i)
	}
	env.expectCode(t, http.MethodPost, "/api/species-lists/resolve", map[string]any{"text": many.String()}, http.StatusBadRequest, "too_many")

	bare := newSpeciesListsEnv(t, false)
	out = bare.expectOK(t, http.MethodPost, "/api/species-lists/resolve", map[string]any{"text": "Turdus merula\na|b\n"})
	if out["labelsAvailable"] != false || len(out["species"].([]any)) != 1 || len(out["unknown"].([]any)) != 1 {
		t.Fatalf("without labels = %v", out)
	}
}

// 18: the runtime settings neither touch nor accept the lists.
func TestRuntimeSettingsKeepSpeciesLists(t *testing.T) {
	env := newSpeciesListsEnv(t, false)
	env.expectOK(t, http.MethodPut, "/api/species-lists/block/Parus%20major", nil)
	postJSON(t, env.ts.URL+"/api/settings/runtime", runtimeWith(map[string]any{"recordSeconds": 12}), http.StatusOK)
	if l := env.lists(t); len(l.Block) != 1 || l.Block[0].ScientificName != "Parus major" {
		t.Fatalf("runtime settings changed the lists: %+v", l)
	}
	postJSON(t, env.ts.URL+"/api/settings/runtime", runtimeWith(map[string]any{"speciesLists": map[string]any{"mode": "allowlist"}}), http.StatusBadRequest)
}

// 19: status card figures, only for authorized callers.
func TestBirdNETStatusSpeciesLists(t *testing.T) {
	env := newSpeciesListsEnv(t, false)
	env.expectOK(t, http.MethodPut, "/api/species-lists/block/Parus%20major", nil)
	out := env.expectOK(t, http.MethodGet, "/api/birdnet/status", nil)
	sl, _ := out["speciesLists"].(map[string]any)
	if sl["mode"] != "all" || sl["block"] != float64(1) || sl["allow"] != float64(0) {
		t.Fatalf("speciesLists = %v", out["speciesLists"])
	}
	if _, ok := out["speciesListFilteredDetections"]; !ok {
		t.Fatalf("speciesListFilteredDetections missing: %v", out)
	}

	ts, _, _ := newProtectedTestServer(t, config.LevelViewOnly, nil)
	var restricted map[string]any
	getJSON(t, ts.URL+"/api/birdnet/status", &restricted)
	if _, ok := restricted["speciesLists"]; ok || restricted["restricted"] != true {
		t.Fatalf("restricted status = %v", restricted)
	}
}

// 20: the live ring leaves out excluded species.
func TestBirdNETDetectionsRingFiltersSpeciesLists(t *testing.T) {
	env := newSpeciesListsEnv(t, false)
	env.manager.SeedDetections(storedBirds(time.Now().UTC()))
	env.expectOK(t, http.MethodPut, "/api/species-lists/block/Parus%20major", nil)
	var out struct {
		Detections []birdnet.Detection `json:"detections"`
	}
	getJSON(t, env.ts.URL+"/api/birdnet/detections", &out)
	if len(out.Detections) != 2 {
		t.Fatalf("ring = %+v, want the two blackbirds", out.Detections)
	}
	for _, d := range out.Detections {
		if d.ScientificName == "Parus major" {
			t.Fatalf("blocked species in the ring: %+v", out.Detections)
		}
	}
}

// The GET payload counts drops per species and suggests not-allowed ones.
func TestSpeciesListsPayloadUsesDrops(t *testing.T) {
	now := time.Now().UTC()
	resp := speciesCandidates(speciesListAllow,
		config.SpeciesLists{Allow: []config.SpeciesListEntry{{ScientificName: "Turdus merula"}}},
		birdnet.GroupFilter{},
		map[string]*storedSpecies{"Turdus merula": {sci: "Turdus merula", count: 5}, "Parus major": {sci: "Parus major", count: 1, lastSeen: now.Add(-time.Hour)}},
		[]birdnet.SpeciesDrop{
			{ScientificName: "Pica pica", Verdict: birdnet.SpeciesNotAllowed, Count: 3, LastAt: now},
			{ScientificName: "Parus major", Verdict: birdnet.SpeciesNotAllowed, Count: 2, LastAt: now},
			{ScientificName: "Strix aluco", Verdict: birdnet.SpeciesBlocked, Count: 9, LastAt: now},
			{ScientificName: "Canis lupus", Verdict: birdnet.SpeciesNotAllowed, Count: 9, LastAt: now},
		},
		func(sci string) string { return sci },
	)
	if len(resp) != 2 || resp[0].ScientificName != "Parus major" || resp[0].Stored != 1 || resp[0].Dropped != 2 ||
		!resp[0].LastHeard.Equal(now) || resp[1].ScientificName != "Pica pica" {
		t.Fatalf("candidates = %+v", resp)
	}
	for _, c := range resp {
		if c.Allowed {
			t.Fatalf("allowed set outside blockCandidates: %+v", c)
		}
	}
}

// Suggestions for the blocked species: everything heard that is not blocked,
// species on the allow list included (marked allowed), stored+dropped first.
func TestSpeciesBlockCandidates(t *testing.T) {
	now := time.Now().UTC()
	resp := speciesCandidates(speciesListBlock,
		config.SpeciesLists{
			Allow: []config.SpeciesListEntry{{ScientificName: "Turdus merula"}},
			Block: []config.SpeciesListEntry{{ScientificName: "Strix aluco"}},
		},
		birdnet.GroupFilter{},
		map[string]*storedSpecies{
			"Turdus merula": {sci: "Turdus merula", count: 5, lastSeen: now},
			"Parus major":   {sci: "Parus major", count: 1, lastSeen: now.Add(-time.Hour)},
			"Strix aluco":   {sci: "Strix aluco", count: 4, lastSeen: now},
		},
		[]birdnet.SpeciesDrop{
			{ScientificName: "Pica pica", Verdict: birdnet.SpeciesNotAllowed, Count: 3, LastAt: now},
			{ScientificName: "Parus major", Verdict: birdnet.SpeciesNotAllowed, Count: 2, LastAt: now},
			{ScientificName: "Strix aluco", Verdict: birdnet.SpeciesBlocked, Count: 9, LastAt: now},
			{ScientificName: "Canis lupus", Verdict: birdnet.SpeciesNotAllowed, Count: 9, LastAt: now},
		},
		func(sci string) string { return sci },
	)
	// Turdus merula 5, Parus major 1+2 = 3, Pica pica 3 (name order breaks the tie).
	want := []string{"Turdus merula", "Parus major", "Pica pica"}
	if len(resp) != len(want) {
		t.Fatalf("blockCandidates = %+v, want %v", resp, want)
	}
	for i, sci := range want {
		if resp[i].ScientificName != sci {
			t.Fatalf("blockCandidates[%d] = %s, want %s (%+v)", i, resp[i].ScientificName, sci, resp)
		}
		if resp[i].Allowed != (sci == "Turdus merula") {
			t.Fatalf("%s allowed = %v", sci, resp[i].Allowed)
		}
	}
	if resp[1].Stored != 1 || resp[1].Dropped != 2 {
		t.Fatalf("Parus major = %+v", resp[1])
	}
}

// The payload carries blockCandidates: blocking a species takes it out of
// both suggestion lists; a species on the allow list stays a block candidate.
func TestSpeciesListsPayloadBlockCandidates(t *testing.T) {
	env := newSpeciesListsEnv(t, false, storedBirds(time.Now().UTC())...)
	payload := env.expectOK(t, http.MethodGet, "/api/species-lists", nil)
	if fmt.Sprint(entryNames(payload["blockCandidates"])) != "[Turdus merula Parus major]" {
		t.Fatalf("blockCandidates = %v", payload["blockCandidates"])
	}
	payload = env.expectOK(t, http.MethodPost, "/api/species-lists", map[string]any{"allow": []string{"Turdus merula"}, "block": []string{"Parus major"}})
	if fmt.Sprint(entryNames(payload["blockCandidates"])) != "[Turdus merula]" {
		t.Fatalf("blockCandidates = %v", payload["blockCandidates"])
	}
	c, _ := payload["blockCandidates"].([]any)
	if entry, _ := c[0].(map[string]any); entry["allowed"] != true {
		t.Fatalf("blockCandidates[0] = %v, want allowed", c[0])
	}
	if items, ok := payload["candidates"].([]any); !ok || len(items) != 0 {
		t.Fatalf("candidates = %v, want []", payload["candidates"])
	}
}
