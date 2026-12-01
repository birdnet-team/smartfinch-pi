package birdnet

// Species catalog (F-26): the classes of the BirdNET model with their German
// and English names, for the species-list search and for matching imported
// lists. Built from the label files on first use (~6500 classes, about 2 MB
// with the folded names and indexes) and rebuilt only when a label file
// appears later.

import (
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/birdnet-team/smartfinch-pi/internal/config"
)

// CatalogEntry is one class of the BirdNET model with its names (F-26).
type CatalogEntry struct {
	ScientificName string
	NameDE         string // "" when de.txt is missing
	NameEN         string // "" when en_us.txt/en_uk.txt is missing
	Group          TaxonGroup

	sciFold, deFold, enFold string
}

// Catalog is the searchable list of model classes, built from the label
// files; immutable after build, so safe for concurrent reads.
type Catalog struct {
	Entries   []CatalogEntry // sorted by ScientificName
	bySci     map[string]int // exact scientific name → index
	bySciFold map[string]int // folded scientific name → index
	byDE      map[string]int // folded German name → index (first wins)
	byEN      map[string]int // folded English name → index (first wins)
}

// foldRunes spells out umlauts and drops accents for FoldSpeciesName.
var foldRunes = map[rune]string{
	'ä': "ae", 'ö': "oe", 'ü': "ue", 'ß': "ss", 'æ': "ae", 'œ': "oe",
	'à': "a", 'á': "a", 'â': "a", 'ã': "a", 'å': "a", 'ā': "a",
	'ç': "c", 'č': "c", 'ć': "c",
	'è': "e", 'é': "e", 'ê': "e", 'ë': "e", 'ē': "e", 'ė': "e", 'ę': "e",
	'ì': "i", 'í': "i", 'î': "i", 'ï': "i", 'ī': "i",
	'ñ': "n", 'ń': "n", 'ň': "n",
	'ò': "o", 'ó': "o", 'ô': "o", 'õ': "o", 'ø': "o", 'ō': "o",
	'ù': "u", 'ú': "u", 'û': "u", 'ū': "u", 'ů': "u",
	'ý': "y", 'ÿ': "y",
	'ž': "z", 'ź': "z", 'ż': "z",
	'š': "s", 'ś': "s",
	'ł': "l", 'ř': "r", 'ď': "d", 'đ': "d", 'ť': "t", 'ğ': "g",
}

// FoldSpeciesName normalizes a species name for search and import matching:
// lower case, umlauts spelled out ("Grünfink" → "gruenfink"), accents
// dropped, apostrophes removed, every other non-letter, non-digit a single
// space, trimmed.
func FoldSpeciesName(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range strings.ToLower(s) {
		if rep, ok := foldRunes[r]; ok {
			b.WriteString(rep)
			continue
		}
		switch {
		case r == '\'' || r == '’' || r == 'ʼ' || r == '`':
			// "Cetti's" → "cettis"
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
		default:
			b.WriteByte(' ')
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

// Catalog returns the catalog of the installed label files, nil when none
// is installed. It is built on first use and rebuilt when a label table
// changed size (a file installed later). Nil-safe.
func (n *SpeciesNames) Catalog() *Catalog {
	if n == nil {
		return nil
	}
	// Table locks n.mu (not reentrant), so fetch before taking catalogMu.
	de, en := n.Table("de"), n.Table("en")
	n.catalogMu.Lock()
	defer n.catalogMu.Unlock()
	if n.catalog != nil && len(de) == n.catalogDE && len(en) == n.catalogEN {
		return n.catalog
	}
	n.catalog, n.catalogDE, n.catalogEN = buildCatalog(de, en), len(de), len(en)
	return n.catalog
}

// buildCatalog joins both tables by scientific name. Names no list could
// store (config.ValidSpeciesName) are left out.
func buildCatalog(de, en SpeciesNameTable) *Catalog {
	if len(de) == 0 && len(en) == 0 {
		return nil
	}
	names := make([]string, 0, max(len(de), len(en)))
	for sci := range de {
		if config.ValidSpeciesName(sci) {
			names = append(names, sci)
		}
	}
	for sci := range en {
		if _, dup := de[sci]; !dup && config.ValidSpeciesName(sci) {
			names = append(names, sci)
		}
	}
	sort.Strings(names)
	c := &Catalog{
		Entries:   make([]CatalogEntry, len(names)),
		bySci:     make(map[string]int, len(names)),
		bySciFold: make(map[string]int, len(names)),
		byDE:      make(map[string]int, len(de)),
		byEN:      make(map[string]int, len(en)),
	}
	first := func(m map[string]int, key string, i int) {
		if _, ok := m[key]; !ok && key != "" {
			m[key] = i
		}
	}
	for i, sci := range names {
		e := CatalogEntry{
			ScientificName: sci,
			NameDE:         de[sci],
			NameEN:         en[sci],
			Group:          ClassifyTaxon(sci),
			sciFold:        FoldSpeciesName(sci),
		}
		e.deFold, e.enFold = FoldSpeciesName(e.NameDE), FoldSpeciesName(e.NameEN)
		c.Entries[i] = e
		c.bySci[sci] = i
		first(c.bySciFold, e.sciFold, i)
		first(c.byDE, e.deFold, i)
		first(c.byEN, e.enFold, i)
	}
	return c
}

// Len is the number of classes; 0 for a nil catalog.
func (c *Catalog) Len() int {
	if c == nil {
		return 0
	}
	return len(c.Entries)
}

// Has reports whether name is exactly the scientific name of a class.
func (c *Catalog) Has(name string) bool {
	if c.Len() == 0 {
		return false
	}
	_, ok := c.bySci[name]
	return ok
}

// Lookup finds a class by scientific name, exactly or folded ("turdus
// MERULA"). Common names are not matched.
func (c *Catalog) Lookup(name string) (CatalogEntry, bool) {
	if c.Len() == 0 {
		return CatalogEntry{}, false
	}
	if i, ok := c.bySci[name]; ok {
		return c.Entries[i], true
	}
	if i, ok := c.bySciFold[FoldSpeciesName(name)]; ok {
		return c.Entries[i], true
	}
	return CatalogEntry{}, false
}

// Search returns up to limit classes matching q, best first: exact name,
// common name starting with q, a word of a common name starting with q,
// scientific name (or one of its words) starting with q, then any
// substring. Ties sort by the common name in lang ("de", else English),
// then the scientific name. Groups keep rejects are skipped; queries
// shorter than two folded characters return nil.
func (c *Catalog) Search(q, lang string, limit int, keep func(TaxonGroup) bool) []CatalogEntry {
	fq := FoldSpeciesName(q)
	if c.Len() == 0 || utf8.RuneCountInString(fq) < 2 || limit < 1 {
		return nil
	}
	type hit struct {
		rank int
		sort string
		i    int
	}
	var hits []hit
	for i, e := range c.Entries {
		if keep != nil && !keep(e.Group) {
			continue
		}
		rank := searchRank(e, fq)
		if rank < 0 {
			continue
		}
		key := e.enFold
		if lang == "de" {
			key = e.deFold
		}
		if key == "" {
			key = e.sciFold
		}
		hits = append(hits, hit{rank, key, i})
	}
	sort.Slice(hits, func(a, b int) bool {
		if hits[a].rank != hits[b].rank {
			return hits[a].rank < hits[b].rank
		}
		if hits[a].sort != hits[b].sort {
			return hits[a].sort < hits[b].sort
		}
		return c.Entries[hits[a].i].ScientificName < c.Entries[hits[b].i].ScientificName
	})
	if len(hits) > limit {
		hits = hits[:limit]
	}
	out := make([]CatalogEntry, len(hits))
	for k, h := range hits {
		out[k] = c.Entries[h.i]
	}
	return out
}

// searchRank is the rank of e for the folded query fq (lower is better),
// -1 when it does not match.
func searchRank(e CatalogEntry, fq string) int {
	wordStart := func(fold string) bool {
		return fold != "" && strings.Contains(" "+fold, " "+fq)
	}
	switch {
	case e.deFold == fq || e.enFold == fq || e.sciFold == fq:
		return 0
	case e.deFold != "" && strings.HasPrefix(e.deFold, fq), e.enFold != "" && strings.HasPrefix(e.enFold, fq):
		return 1
	case wordStart(e.deFold) || wordStart(e.enFold):
		return 2
	case wordStart(e.sciFold):
		return 3
	case strings.Contains(e.deFold, fq) || strings.Contains(e.enFold, fq) || strings.Contains(e.sciFold, fq):
		return 4
	}
	return -1
}

// ResolvedLine is one name line of an imported species list.
type ResolvedLine struct {
	Line           int    `json:"line"`           // 1-based
	Input          string `json:"input"`          // trimmed line, cut to 100 runes
	ScientificName string `json:"scientificName"` // canonical; "" = not found
	Duplicate      bool   `json:"duplicate"`      // name already on an earlier line
}

// maxResolvedInput bounds the echoed input of a line.
const maxResolvedInput = 100

// ResolveSpeciesLines matches the lines of an imported list (BirdNET format
// "Scientific_Common", or one scientific, German or English name per line;
// "_", tab, ";" or "," separate two names). Empty lines and "#" comments are
// skipped but counted. With a catalog the first match wins: scientific name
// exact, scientific folded, German, English, then the part after the
// separator as German or English name. Without one, a syntactically valid
// first part is taken as is.
func ResolveSpeciesLines(text string, c *Catalog) []ResolvedLine {
	text = strings.TrimPrefix(text, "FEFF")
	var out []ResolvedLine
	seen := map[string]bool{}
	for i, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(strings.TrimRight(raw, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		a, b := line, ""
		if k := strings.IndexAny(line, "_\t;,"); k >= 0 {
			a, b = strings.TrimSpace(line[:k]), strings.TrimSpace(line[k+1:])
		}
		r := ResolvedLine{Line: i + 1, Input: cutRunes(line, maxResolvedInput)}
		if c.Len() > 0 {
			r.ScientificName = c.resolveName(a, b)
		} else if config.ValidSpeciesName(a) {
			r.ScientificName = a
		}
		if r.ScientificName != "" {
			r.Duplicate = seen[r.ScientificName]
			seen[r.ScientificName] = true
		}
		out = append(out, r)
	}
	return out
}

// resolveName matches the two parts of an import line (see
// ResolveSpeciesLines); "" when nothing matches.
func (c *Catalog) resolveName(a, b string) string {
	if i, ok := c.bySci[a]; ok {
		return c.Entries[i].ScientificName
	}
	fa := FoldSpeciesName(a)
	for _, m := range []map[string]int{c.bySciFold, c.byDE, c.byEN} {
		if i, ok := m[fa]; ok && fa != "" {
			return c.Entries[i].ScientificName
		}
	}
	if b == "" {
		return ""
	}
	fb := FoldSpeciesName(b)
	for _, m := range []map[string]int{c.byDE, c.byEN} {
		if i, ok := m[fb]; ok && fb != "" {
			return c.Entries[i].ScientificName
		}
	}
	return ""
}

// cutRunes cuts s to at most n runes.
func cutRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return string(r[:n])
}
