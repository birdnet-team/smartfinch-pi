package web

// Species lists (F-26): the allow list and the blocked species, edited in
// the settings (analysis area) and from a detection's delete dialog. The
// lists live in the config (runtime.species_lists); the worker drops
// excluded species before storing, and the detection store hides stored
// ones (SetSpeciesView). Deleting hidden detections needs detection_delete.

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/birdnet-team/smartfinch-pi/internal/birdnet"
	"github.com/birdnet-team/smartfinch-pi/internal/config"
)

const (
	speciesListAllow = "allow"
	speciesListBlock = "block"

	maxSpeciesCandidates = 200
	maxSpeciesImportText = 64 << 10 // bytes
	defaultCatalogLimit  = 20
	maxCatalogLimit      = 50
)

var (
	errAllowlistEmpty = errors.New("the allow list must not be empty in allowlist mode")
	errTooMany        = errors.New("a species list would exceed the maximum number of entries")
)

// speciesListEntryJSON is one list entry in GET /api/species-lists.
type speciesListEntryJSON struct {
	ScientificName string     `json:"scientificName"`
	CommonName     string     `json:"commonName"`
	AddedAt        time.Time  `json:"addedAt"`
	Source         string     `json:"source"`
	Stored         int        `json:"stored"`
	Dropped        int        `json:"dropped"`
	LastDropped    *time.Time `json:"lastDropped,omitempty"`
	Blocked        bool       `json:"blocked,omitempty"` // allow only
	GroupOff       bool       `json:"groupOff,omitempty"`
	Unknown        bool       `json:"unknown,omitempty"`
	Expected       *bool      `json:"expected,omitempty"` // allow only; nil = unknown
}

// speciesCandidateJSON is a species heard but not on the target list
// (candidates: the allow list, blockCandidates: the blocked species).
type speciesCandidateJSON struct {
	ScientificName string    `json:"scientificName"`
	CommonName     string    `json:"commonName"`
	Stored         int       `json:"stored"`
	Dropped        int       `json:"dropped"`
	LastHeard      time.Time `json:"lastHeard"`
	Allowed        bool      `json:"allowed,omitempty"` // blockCandidates only
}

type speciesHiddenJSON struct {
	Detections int `json:"detections"`
	Species    int `json:"species"`
}

// speciesListsResponse is GET /api/species-lists (api.md).
type speciesListsResponse struct {
	Mode            string                 `json:"mode"`
	Allow           []speciesListEntryJSON `json:"allow"`
	Block           []speciesListEntryJSON `json:"block"`
	Candidates      []speciesCandidateJSON `json:"candidates"`
	BlockCandidates []speciesCandidateJSON `json:"blockCandidates"`
	Hidden          speciesHiddenJSON      `json:"hidden"`
	WouldHide       speciesHiddenJSON      `json:"wouldHide"`
	DroppedSince    time.Time              `json:"droppedSince"`
	LabelsAvailable bool                   `json:"labelsAvailable"`
	MaxEntries      int                    `json:"maxEntries"`
}

// storedSpecies is one species of StoredSpecies merged by scientific name
// (or common name for rows without one).
type storedSpecies struct {
	sci, common string
	count       int
	lastSeen    time.Time
}

// canonicalSpecies checks a name for a list and returns the model's
// scientific name, or an error code: invalid_species (syntax),
// unknown_species (not a label, only with label files) or never_stored
// (human or noise class).
func (s *Server) canonicalSpecies(name string) (sci, code string) {
	name = strings.TrimSpace(name)
	if !config.ValidSpeciesName(name) {
		return "", "invalid_species"
	}
	sci = name
	if cat := s.names.Catalog(); cat.Len() > 0 {
		e, ok := cat.Lookup(name)
		if !ok {
			return "", "unknown_species"
		}
		sci = e.ScientificName
	}
	if g := birdnet.ClassifyTaxon(sci); g == birdnet.GroupHuman || g == birdnet.GroupNoise {
		return "", "never_stored"
	}
	return sci, ""
}

// applySpeciesView hides stored detections the saved lists exclude.
func (s *Server) applySpeciesView(rt config.RuntimeConfig) {
	if v, ok := s.detections.(birdnet.SpeciesViewSetter); ok {
		v.SetSpeciesView(birdnet.SpeciesFilterFromConfig(rt))
	}
}

// speciesVerdict is why the lists hide species key ("" = they do not): only
// for keys that are scientific names of the model, so typos and old keys
// (common names) never count.
func (s *Server) speciesVerdict(key string) string {
	if !config.ValidSpeciesName(key) {
		return ""
	}
	if cat := s.names.Catalog(); cat.Len() > 0 && !cat.Has(key) {
		return ""
	}
	cfg, err := s.store.Load()
	if err != nil {
		return ""
	}
	return birdnet.SpeciesFilterFromConfig(cfg.Runtime).Verdict(key)
}

// storedSpeciesMerged returns the stored species (hidden ones included)
// merged by key; nil without a database.
func (s *Server) storedSpeciesMerged() ([]*storedSpecies, error) {
	if !s.repoReady() {
		return nil, nil
	}
	rows, err := s.detections.StoredSpecies()
	if err != nil {
		return nil, err
	}
	index := map[string]*storedSpecies{}
	var out []*storedSpecies
	for _, sp := range rows {
		key := sp.ScientificName
		if key == "" {
			key = sp.CommonName
		}
		e, ok := index[key]
		if !ok {
			e = &storedSpecies{sci: sp.ScientificName}
			index[key] = e
			out = append(out, e)
		}
		e.count += sp.Count
		if sp.LastSeen.After(e.lastSeen) {
			e.lastSeen = sp.LastSeen
		}
		if e.common == "" {
			e.common = sp.CommonName
		}
	}
	return out, nil
}

// hiddenBy counts the stored detections and species filter hides.
func hiddenBy(filter birdnet.SpeciesFilter, stored []*storedSpecies) speciesHiddenJSON {
	var h speciesHiddenJSON
	for _, sp := range stored {
		if filter.Verdict(sp.sci) != "" {
			h.Detections += sp.count
			h.Species++
		}
	}
	return h
}

// speciesListsPayload builds the GET /api/species-lists answer for cfg.
func (s *Server) speciesListsPayload(cfg config.Config) (speciesListsResponse, error) {
	filter := birdnet.SpeciesFilterFromConfig(cfg.Runtime)
	groups := birdnet.GroupFilterFromConfig(cfg.Runtime)
	names := s.speciesNameTable()
	cat := s.names.Catalog()

	stored, err := s.storedSpeciesMerged()
	if err != nil {
		return speciesListsResponse{}, err
	}
	storedBySci := make(map[string]*storedSpecies, len(stored))
	for _, sp := range stored {
		if sp.sci != "" {
			storedBySci[sp.sci] = sp
		}
	}

	var since time.Time
	var drops []birdnet.SpeciesDrop
	var expected map[string]struct{}
	expOK := false
	if s.birdnet != nil {
		since, drops = s.birdnet.SpeciesListDrops()
		expected, expOK = s.birdnet.ExpectedNow(birdnet.RangeFilterFromConfig(cfg.Runtime), time.Now())
	}
	dropBySci := make(map[string]birdnet.SpeciesDrop, len(drops))
	for _, d := range drops {
		if d.ScientificName != "" {
			dropBySci[d.ScientificName] = d
		}
	}

	commonName := func(sci string) string {
		fallback := sci
		if d, ok := dropBySci[sci]; ok && d.CommonName != "" {
			fallback = d.CommonName
		}
		if sp, ok := storedBySci[sci]; ok && sp.common != "" {
			fallback = sp.common
		}
		return names.Name(sci, fallback)
	}
	entries := func(list []config.SpeciesListEntry, isAllow bool) []speciesListEntryJSON {
		out := make([]speciesListEntryJSON, 0, len(list))
		for _, e := range list {
			sci := e.ScientificName
			group := birdnet.ClassifyTaxon(sci)
			j := speciesListEntryJSON{
				ScientificName: sci,
				CommonName:     commonName(sci),
				AddedAt:        e.AddedAt,
				Source:         e.Source,
				GroupOff:       !groups.Keeps(group),
				Unknown:        cat.Len() > 0 && !cat.Has(sci),
			}
			if sp, ok := storedBySci[sci]; ok {
				j.Stored = sp.count
			}
			if d, ok := dropBySci[sci]; ok {
				j.Dropped = d.Count
				last := d.LastAt
				j.LastDropped = &last
			}
			if isAllow {
				_, j.Blocked = filter.Block[sci]
				if expOK && group == birdnet.GroupBird {
					_, ok := expected[sci]
					j.Expected = &ok
				}
			}
			out = append(out, j)
		}
		sort.SliceStable(out, func(a, b int) bool {
			fa, fb := birdnet.FoldSpeciesName(out[a].CommonName), birdnet.FoldSpeciesName(out[b].CommonName)
			if fa != fb {
				return fa < fb
			}
			return out[a].ScientificName < out[b].ScientificName
		})
		return out
	}

	lists := cfg.Runtime.SpeciesLists
	resp := speciesListsResponse{
		Mode:            lists.Mode,
		Allow:           entries(lists.Allow, true),
		Block:           entries(lists.Block, false),
		Hidden:          hiddenBy(filter, stored),
		DroppedSince:    since,
		LabelsAvailable: cat.Len() > 0,
		MaxEntries:      config.MaxSpeciesListEntries,
	}
	would := cfg.Runtime
	would.SpeciesLists.Mode = config.SpeciesModeAllowlist
	resp.WouldHide = hiddenBy(birdnet.SpeciesFilterFromConfig(would), stored)
	resp.Candidates = speciesCandidates(speciesListAllow, lists, groups, storedBySci, drops, commonName)
	resp.BlockCandidates = speciesCandidates(speciesListBlock, lists, groups, storedBySci, drops, commonName)
	return resp, nil
}

// speciesCandidates lists species the station stored (hidden ones included)
// or dropped as not allowed that are not on the target list and in a group
// that is kept, most heard first, at most maxSpeciesCandidates. For the allow
// list (target allow) blocked species are left out as well; for the blocked
// species (target block) species on the allow list stay in, marked allowed.
func speciesCandidates(target string, lists config.SpeciesLists, groups birdnet.GroupFilter, storedBySci map[string]*storedSpecies,
	drops []birdnet.SpeciesDrop, commonName func(string) string) []speciesCandidateJSON {
	listed := make(map[string]bool, len(lists.Allow)+len(lists.Block))
	allowed := make(map[string]bool, len(lists.Allow))
	for _, e := range lists.Allow {
		allowed[e.ScientificName] = true
		if target == speciesListAllow {
			listed[e.ScientificName] = true
		}
	}
	for _, e := range lists.Block {
		listed[e.ScientificName] = true
	}
	bySci := map[string]*speciesCandidateJSON{}
	add := func(sci string) *speciesCandidateJSON {
		if sci == "" || listed[sci] || !groups.Keeps(birdnet.ClassifyTaxon(sci)) {
			return nil
		}
		c, ok := bySci[sci]
		if !ok {
			c = &speciesCandidateJSON{
				ScientificName: sci,
				CommonName:     commonName(sci),
				Allowed:        target == speciesListBlock && allowed[sci],
			}
			bySci[sci] = c
		}
		return c
	}
	for sci, sp := range storedBySci {
		if c := add(sci); c != nil {
			c.Stored = sp.count
			if sp.lastSeen.After(c.LastHeard) {
				c.LastHeard = sp.lastSeen
			}
		}
	}
	for _, d := range drops {
		if d.Verdict != birdnet.SpeciesNotAllowed {
			continue
		}
		if c := add(d.ScientificName); c != nil {
			c.Dropped += d.Count
			if d.LastAt.After(c.LastHeard) {
				c.LastHeard = d.LastAt
			}
		}
	}
	out := make([]speciesCandidateJSON, 0, len(bySci))
	for _, c := range bySci {
		out = append(out, *c)
	}
	sort.Slice(out, func(a, b int) bool {
		na, nb := out[a].Stored+out[a].Dropped, out[b].Stored+out[b].Dropped
		if na != nb {
			return na > nb
		}
		fa, fb := birdnet.FoldSpeciesName(out[a].CommonName), birdnet.FoldSpeciesName(out[b].CommonName)
		if fa != fb {
			return fa < fb
		}
		return out[a].ScientificName < out[b].ScientificName
	})
	if len(out) > maxSpeciesCandidates {
		out = out[:maxSpeciesCandidates]
	}
	return out
}

// deleteSpeciesKeys deletes every stored detection of the species keys
// (scientific name, or common name for rows without one) with their clips
// and cached spectrograms; it returns the number deleted.
func (s *Server) deleteSpeciesKeys(keys []string) (int, error) {
	ids, orphans, err := s.detections.DeleteSpecies(keys)
	if err != nil {
		return 0, err
	}
	for _, p := range orphans {
		_ = os.Remove(p)
	}
	for _, id := range ids {
		s.removeAudioAndSpectrogram("", id)
	}
	s.refreshStorage()
	return len(ids), nil
}

// writeSpeciesError answers 400 with an error code (and the species name
// for name errors).
func (s *Server) writeSpeciesError(w http.ResponseWriter, code, species string) {
	messages := map[string]string{
		"invalid_request": "set at least one of mode, allow, block",
		"invalid_mode":    "mode must be all or allowlist",
		"invalid_source":  "unknown source",
		"invalid_species": "invalid species name",
		"unknown_species": "the model does not know this species",
		"never_stored":    "human voices and noises are never stored",
		"too_many":        fmt.Sprintf("at most %d species per list", config.MaxSpeciesListEntries),
		"allowlist_empty": errAllowlistEmpty.Error(),
		"invalid_list":    "list must be allow or block",
		"too_large":       fmt.Sprintf("the text must be at most %d bytes", maxSpeciesImportText),
	}
	body := map[string]any{"error": messages[code], "code": code}
	if species != "" {
		body["species"] = species
	}
	s.writeJSON(w, http.StatusBadRequest, body)
}

// writeSaveError maps the mutators' sentinel errors to 400 codes.
func (s *Server) writeSaveError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errAllowlistEmpty):
		s.writeSpeciesError(w, "allowlist_empty", "")
	case errors.Is(err, errTooMany):
		s.writeSpeciesError(w, "too_many", "")
	default:
		s.writeError(w, http.StatusInternalServerError, "save config: "+err.Error())
	}
}

// checkSpeciesLists is the invariant every mutator ends with.
func checkSpeciesLists(l config.SpeciesLists) error {
	if len(l.Allow) > config.MaxSpeciesListEntries || len(l.Block) > config.MaxSpeciesListEntries {
		return errTooMany
	}
	if l.Mode == config.SpeciesModeAllowlist && len(l.Allow) == 0 {
		return errAllowlistEmpty
	}
	return nil
}

// speciesListByName returns the list named in the path.
func speciesListByName(l *config.SpeciesLists, name string) (*[]config.SpeciesListEntry, bool) {
	switch name {
	case speciesListAllow:
		return &l.Allow, true
	case speciesListBlock:
		return &l.Block, true
	}
	return nil, false
}

// handleSpeciesListsGet: GET /api/species-lists.
func (s *Server) handleSpeciesListsGet(w http.ResponseWriter, r *http.Request) {
	cfg, err := s.store.Load()
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, "load config: "+err.Error())
		return
	}
	s.writeSpeciesListsPayload(w, cfg)
}

func (s *Server) writeSpeciesListsPayload(w http.ResponseWriter, cfg config.Config) {
	resp, err := s.speciesListsPayload(cfg)
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.writeJSON(w, http.StatusOK, resp)
}

// canonicalNames checks and canonicalizes a requested list; duplicates are
// merged silently. On error it returns the code and the offending input.
func (s *Server) canonicalNames(in []string) ([]string, string, string) {
	out := make([]string, 0, len(in))
	seen := make(map[string]bool, len(in))
	for _, name := range in {
		sci, code := s.canonicalSpecies(name)
		if code != "" {
			return nil, code, name
		}
		if !seen[sci] {
			seen[sci] = true
			out = append(out, sci)
		}
	}
	if len(out) > config.MaxSpeciesListEntries {
		return nil, "too_many", ""
	}
	return out, "", ""
}

// mergeSpeciesEntries applies requested names to a stored list: merge adds
// new names; otherwise the names replace the list. Names already stored keep
// their entry (time and source).
func mergeSpeciesEntries(stored []config.SpeciesListEntry, names []string, merge bool, source string, now time.Time) []config.SpeciesListEntry {
	byName := make(map[string]config.SpeciesListEntry, len(stored))
	for _, e := range stored {
		byName[e.ScientificName] = e
	}
	var out []config.SpeciesListEntry
	if merge {
		out = append(out, stored...)
	}
	for _, name := range names {
		if e, ok := byName[name]; ok {
			if !merge {
				out = append(out, e)
			}
			continue
		}
		byName[name] = config.SpeciesListEntry{ScientificName: name, AddedAt: now, Source: source}
		out = append(out, byName[name])
	}
	if out == nil {
		out = []config.SpeciesListEntry{}
	}
	return out
}

// handleSpeciesListsUpdate: POST /api/species-lists sets the mode and/or
// replaces or extends the lists.
func (s *Server) handleSpeciesListsUpdate(w http.ResponseWriter, r *http.Request) {
	// Pointers tell "absent" from "empty".
	var req struct {
		Mode   *string   `json:"mode"`
		Allow  *[]string `json:"allow"`
		Block  *[]string `json:"block"`
		Merge  bool      `json:"merge"`
		Source string    `json:"source"`
	}
	if !s.readJSON(w, r, &req) {
		return
	}
	if req.Mode == nil && req.Allow == nil && req.Block == nil {
		s.writeSpeciesError(w, "invalid_request", "")
		return
	}
	if req.Mode != nil && *req.Mode != config.SpeciesModeAll && *req.Mode != config.SpeciesModeAllowlist {
		s.writeSpeciesError(w, "invalid_mode", "")
		return
	}
	source := req.Source
	if source == "" {
		source = config.SpeciesSourceManual
	}
	if source != config.SpeciesSourceManual && source != config.SpeciesSourceImport {
		s.writeSpeciesError(w, "invalid_source", "")
		return
	}
	var allow, block []string
	for _, in := range []struct {
		names *[]string
		out   *[]string
	}{{req.Allow, &allow}, {req.Block, &block}} {
		if in.names == nil {
			continue
		}
		names, code, species := s.canonicalNames(*in.names)
		if code != "" {
			s.writeSpeciesError(w, code, species)
			return
		}
		*in.out = names
	}
	now := time.Now().UTC()
	// Merging with the stored lists and the checks happen in the mutator,
	// so concurrent edits from two browsers lose nothing.
	cfg, err := s.store.Save(func(c *config.Config) error {
		l := &c.Runtime.SpeciesLists
		if req.Allow != nil {
			l.Allow = mergeSpeciesEntries(l.Allow, allow, req.Merge, source, now)
		}
		if req.Block != nil {
			l.Block = mergeSpeciesEntries(l.Block, block, req.Merge, source, now)
		}
		if req.Mode != nil {
			l.Mode = *req.Mode
		}
		return checkSpeciesLists(*l)
	})
	if err != nil {
		s.writeSaveError(w, err)
		return
	}
	s.applySpeciesView(cfg.Runtime)
	s.writeSpeciesListsPayload(w, cfg)
}

// writeSpeciesEntryResult is the answer of PUT/DELETE on one entry.
func (s *Server) writeSpeciesEntryResult(w http.ResponseWriter, cfg config.Config, changed bool) {
	l := cfg.Runtime.SpeciesLists
	s.writeJSON(w, http.StatusOK, map[string]any{
		"mode": l.Mode, "allowCount": len(l.Allow), "blockCount": len(l.Block), "changed": changed,
	})
}

// handleSpeciesListEntryPut: PUT /api/species-lists/{list}/{name} adds one
// species (idempotent).
func (s *Server) handleSpeciesListEntryPut(w http.ResponseWriter, r *http.Request) {
	listName := r.PathValue("list")
	if listName != speciesListAllow && listName != speciesListBlock {
		s.writeJSON(w, http.StatusNotFound, map[string]any{"error": "unknown list", "code": "unknown_list"})
		return
	}
	var req struct {
		Source string `json:"source"`
	}
	if !s.readOptionalJSON(w, r, &req) {
		return
	}
	source := req.Source
	if source == "" {
		source = config.SpeciesSourceManual
	}
	if source != config.SpeciesSourceManual && source != config.SpeciesSourceDetection {
		s.writeSpeciesError(w, "invalid_source", "")
		return
	}
	name := r.PathValue("name")
	sci, code := s.canonicalSpecies(name)
	if code != "" {
		s.writeSpeciesError(w, code, name)
		return
	}
	now := time.Now().UTC()
	changed := false
	cfg, err := s.store.Save(func(c *config.Config) error {
		changed = false
		list, _ := speciesListByName(&c.Runtime.SpeciesLists, listName)
		for _, e := range *list {
			if e.ScientificName == sci {
				return nil
			}
		}
		if len(*list) >= config.MaxSpeciesListEntries {
			return errTooMany
		}
		*list = append(*list, config.SpeciesListEntry{ScientificName: sci, AddedAt: now, Source: source})
		changed = true
		return checkSpeciesLists(c.Runtime.SpeciesLists)
	})
	if err != nil {
		s.writeSaveError(w, err)
		return
	}
	if changed {
		s.applySpeciesView(cfg.Runtime)
	}
	s.writeSpeciesEntryResult(w, cfg, changed)
}

// handleSpeciesListEntryDelete: DELETE /api/species-lists/{list}/{name}
// removes one species (idempotent). The name is only checked for syntax, so
// entries the model no longer knows can be removed.
func (s *Server) handleSpeciesListEntryDelete(w http.ResponseWriter, r *http.Request) {
	listName := r.PathValue("list")
	if listName != speciesListAllow && listName != speciesListBlock {
		s.writeJSON(w, http.StatusNotFound, map[string]any{"error": "unknown list", "code": "unknown_list"})
		return
	}
	name := strings.TrimSpace(r.PathValue("name"))
	if !config.ValidSpeciesName(name) {
		s.writeSpeciesError(w, "invalid_species", r.PathValue("name"))
		return
	}
	changed := false
	cfg, err := s.store.Save(func(c *config.Config) error {
		changed = false
		list, _ := speciesListByName(&c.Runtime.SpeciesLists, listName)
		kept := make([]config.SpeciesListEntry, 0, len(*list))
		for _, e := range *list {
			if e.ScientificName == name {
				changed = true
				continue
			}
			kept = append(kept, e)
		}
		*list = kept
		return checkSpeciesLists(c.Runtime.SpeciesLists)
	})
	if err != nil {
		s.writeSaveError(w, err)
		return
	}
	if changed {
		s.applySpeciesView(cfg.Runtime)
	}
	s.writeSpeciesEntryResult(w, cfg, changed)
}

// handleSpeciesListsHiddenDelete: DELETE /api/species-lists/hidden deletes
// every stored detection the lists hide right now (protected, F-41).
func (s *Server) handleSpeciesListsHiddenDelete(w http.ResponseWriter, r *http.Request) {
	if !s.repoReady() {
		s.writeError(w, http.StatusServiceUnavailable, "detection storage unavailable")
		return
	}
	cfg, err := s.store.Load()
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, "load config: "+err.Error())
		return
	}
	filter := birdnet.SpeciesFilterFromConfig(cfg.Runtime)
	if !filter.Active() {
		s.writeJSON(w, http.StatusOK, map[string]any{"deleted": 0})
		return
	}
	stored, err := s.storedSpeciesMerged()
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	var keys []string
	for _, sp := range stored {
		if filter.Verdict(sp.sci) == "" {
			continue
		}
		key := sp.sci
		if key == "" {
			key = sp.common
		}
		keys = append(keys, key)
	}
	if len(keys) == 0 {
		s.writeJSON(w, http.StatusOK, map[string]any{"deleted": 0})
		return
	}
	deleted, err := s.deleteSpeciesKeys(keys)
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"deleted": deleted})
}

// handleSpeciesListsExport: GET /api/species-lists/export?list=allow|block
// as a BirdNET species list ("Scientific_Common" per line, English names
// like BirdNET-Analyzer's lists).
func (s *Server) handleSpeciesListsExport(w http.ResponseWriter, r *http.Request) {
	listName := r.URL.Query().Get("list")
	cfg, err := s.store.Load()
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, "load config: "+err.Error())
		return
	}
	list, ok := speciesListByName(&cfg.Runtime.SpeciesLists, listName)
	if !ok {
		s.writeSpeciesError(w, "invalid_list", "")
		return
	}
	names := make([]string, 0, len(*list))
	for _, e := range *list {
		names = append(names, e.ScientificName)
	}
	sort.Strings(names)
	en := s.names.Table("en")
	var b strings.Builder
	fmt.Fprintf(&b, "# Smartfinch Pi species list (%s)\n", listName)
	b.WriteString("# Format: Scientific name_Common name, one species per line (BirdNET species list)\n")
	fmt.Fprintf(&b, "# Exported %s\n", time.Now().Format("2006-01-02"))
	for _, sci := range names {
		fmt.Fprintf(&b, "%s_%s\n", sci, en.Name(sci, sci))
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="smartfinch-species-`+listName+`.txt"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(b.String()))
}

// catalogName is the common name of a catalog entry in lang (F-31), falling
// back to the other language and then the scientific name.
func catalogName(e birdnet.CatalogEntry, lang string) string {
	first, second := e.NameEN, e.NameDE
	if lang == "de" {
		first, second = e.NameDE, e.NameEN
	}
	switch {
	case first != "":
		return first
	case second != "":
		return second
	}
	return e.ScientificName
}

// handleSpeciesCatalog: GET /api/species-lists/catalog?q=…&limit=… searches
// the model's classes (not human, noise or switched-off groups).
func (s *Server) handleSpeciesCatalog(w http.ResponseWriter, r *http.Request) {
	cat := s.names.Catalog()
	if cat.Len() == 0 {
		s.writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "species names are not installed", "code": "labels_unavailable"})
		return
	}
	cfg, err := s.store.Load()
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, "load config: "+err.Error())
		return
	}
	limit, err := strconv.Atoi(r.URL.Query().Get("limit"))
	if err != nil {
		limit = defaultCatalogLimit
	}
	limit = min(max(limit, 1), maxCatalogLimit)
	lang := cfg.Device.EffectiveSpeciesLanguage()
	filter := birdnet.SpeciesFilterFromConfig(cfg.Runtime)
	allowed := make(map[string]bool, len(cfg.Runtime.SpeciesLists.Allow))
	for _, e := range cfg.Runtime.SpeciesLists.Allow {
		allowed[e.ScientificName] = true
	}
	type result struct {
		ScientificName string             `json:"scientificName"`
		CommonName     string             `json:"commonName"`
		Group          birdnet.TaxonGroup `json:"group"`
		Allowed        bool               `json:"allowed"`
		Blocked        bool               `json:"blocked"`
	}
	out := []result{}
	for _, e := range cat.Search(r.URL.Query().Get("q"), lang, limit, birdnet.GroupFilterFromConfig(cfg.Runtime).Keeps) {
		_, blocked := filter.Block[e.ScientificName]
		out = append(out, result{
			ScientificName: e.ScientificName,
			CommonName:     catalogName(e, lang),
			Group:          e.Group,
			Allowed:        allowed[e.ScientificName],
			Blocked:        blocked,
		})
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"species": out})
}

// handleSpeciesResolve: POST /api/species-lists/resolve checks an imported
// list and sorts its lines into species, ignored and unknown.
func (s *Server) handleSpeciesResolve(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Text string `json:"text"`
	}
	if !s.readJSON(w, r, &req) {
		return
	}
	if len(req.Text) > maxSpeciesImportText {
		s.writeSpeciesError(w, "too_large", "")
		return
	}
	cat := s.names.Catalog()
	lines := birdnet.ResolveSpeciesLines(req.Text, cat)
	if len(lines) > config.MaxSpeciesListEntries {
		s.writeSpeciesError(w, "too_many", "")
		return
	}
	cfg, err := s.store.Load()
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, "load config: "+err.Error())
		return
	}
	groups := birdnet.GroupFilterFromConfig(cfg.Runtime)
	filter := birdnet.SpeciesFilterFromConfig(cfg.Runtime)
	allowed := make(map[string]bool, len(cfg.Runtime.SpeciesLists.Allow))
	for _, e := range cfg.Runtime.SpeciesLists.Allow {
		allowed[e.ScientificName] = true
	}
	names := s.speciesNameTable()

	type found struct {
		Line           int    `json:"line"`
		Input          string `json:"input"`
		ScientificName string `json:"scientificName"`
		CommonName     string `json:"commonName"`
		Allowed        bool   `json:"allowed"`
		Blocked        bool   `json:"blocked"`
	}
	type ignored struct {
		Line           int    `json:"line"`
		Input          string `json:"input"`
		ScientificName string `json:"scientificName"`
		CommonName     string `json:"commonName"`
		Reason         string `json:"reason"`
	}
	type unknown struct {
		Line  int    `json:"line"`
		Input string `json:"input"`
	}
	resp := struct {
		Species         []found   `json:"species"`
		Ignored         []ignored `json:"ignored"`
		Unknown         []unknown `json:"unknown"`
		LabelsAvailable bool      `json:"labelsAvailable"`
	}{Species: []found{}, Ignored: []ignored{}, Unknown: []unknown{}, LabelsAvailable: cat.Len() > 0}
	for _, l := range lines {
		if l.ScientificName == "" {
			resp.Unknown = append(resp.Unknown, unknown{Line: l.Line, Input: l.Input})
			continue
		}
		common := names.Name(l.ScientificName, l.ScientificName)
		reason := ""
		switch g := birdnet.ClassifyTaxon(l.ScientificName); {
		case l.Duplicate:
			reason = "duplicate"
		case g == birdnet.GroupHuman || g == birdnet.GroupNoise:
			reason = "never_stored"
		case !groups.Keeps(g):
			reason = "group_off"
		}
		if reason != "" {
			resp.Ignored = append(resp.Ignored, ignored{Line: l.Line, Input: l.Input, ScientificName: l.ScientificName, CommonName: common, Reason: reason})
			continue
		}
		_, blocked := filter.Block[l.ScientificName]
		resp.Species = append(resp.Species, found{
			Line: l.Line, Input: l.Input, ScientificName: l.ScientificName, CommonName: common,
			Allowed: allowed[l.ScientificName], Blocked: blocked,
		})
	}
	s.writeJSON(w, http.StatusOK, resp)
}
