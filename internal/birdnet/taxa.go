package birdnet

import (
	"strings"

	"github.com/birdnet-team/smartfinch-pi/internal/config"
)

// TaxonGroup is the coarse group of a BirdNET class. BirdNET v2.4 is a bird
// model, but its 6522 labels also contain mammals, insects, amphibians
// (mostly North American species), human sounds and technical noises. The
// app shows birds; the other animal groups are opt-in, and human and
// technical sounds are never kept.
type TaxonGroup string

const (
	GroupBird      TaxonGroup = "bird"
	GroupMammal    TaxonGroup = "mammal"
	GroupInsect    TaxonGroup = "insect"
	GroupAmphibian TaxonGroup = "amphibian"
	// GroupHuman is never stored: recordings of human voices are
	// personal data (privacy.md, F-29).
	GroupHuman TaxonGroup = "human"
	// GroupNoise covers technical sounds (sirens, engines, …); never stored.
	GroupNoise TaxonGroup = "noise"
)

// The tables below were derived from the BirdNET v2.4 label files
// (BirdNET_GLOBAL_6K_V2.4, en_us/de): every class that is not a bird. The
// label's scientific part is what the sidecar reports as scientificName —
// for the special classes it is an English word ("Siren", "Human vocal").

// labelGroups maps complete scientific names (special classes and mammals).
var labelGroups = map[string]TaxonGroup{
	"Human non-vocal": GroupHuman,
	"Human vocal":     GroupHuman,
	"Human whistle":   GroupHuman,

	"Engine":        GroupNoise,
	"Environmental": GroupNoise,
	"Fireworks":     GroupNoise,
	"Gun":           GroupNoise,
	"Noise":         GroupNoise,
	"Power tools":   GroupNoise,
	"Siren":         GroupNoise,

	"Dog":                     GroupMammal,
	"Alouatta pigra":          GroupMammal, // Mexican Black Howler Monkey
	"Canis latrans":           GroupMammal, // Coyote
	"Canis lupus":             GroupMammal, // Gray Wolf
	"Odocoileus virginianus":  GroupMammal, // White-tailed Deer
	"Sciurus carolinensis":    GroupMammal, // Eastern Gray Squirrel
	"Tamias striatus":         GroupMammal, // Eastern Chipmunk
	"Tamiasciurus hudsonicus": GroupMammal, // Red Squirrel
}

// genusGroups maps genera whose BirdNET classes are all non-birds.
var genusGroups = map[string]TaxonGroup{
	// Frogs and toads
	"Acris":             GroupAmphibian,
	"Anaxyrus":          GroupAmphibian,
	"Dryophytes":        GroupAmphibian,
	"Eleutherodactylus": GroupAmphibian,
	"Gastrophryne":      GroupAmphibian,
	"Hyliola":           GroupAmphibian,
	"Incilius":          GroupAmphibian,
	"Lithobates":        GroupAmphibian,
	"Pseudacris":        GroupAmphibian,
	"Scaphiopus":        GroupAmphibian,
	"Spea":              GroupAmphibian,

	// Crickets, katydids, bees
	"Allonemobius":    GroupInsect,
	"Amblycorypha":    GroupInsect,
	"Anaxipha":        GroupInsect,
	"Apis":            GroupInsect,
	"Atlanticus":      GroupInsect,
	"Conocephalus":    GroupInsect,
	"Cyrtoxipha":      GroupInsect,
	"Eunemobius":      GroupInsect,
	"Gryllus":         GroupInsect,
	"Microcentrum":    GroupInsect,
	"Miogryllus":      GroupInsect,
	"Neoconocephalus": GroupInsect,
	"Neonemobius":     GroupInsect,
	"Oecanthus":       GroupInsect,
	"Orchelimum":      GroupInsect,
	"Orocharis":       GroupInsect,
	"Phyllopalpus":    GroupInsect,
	"Pterophylla":     GroupInsect,
	"Scudderia":       GroupInsect,
}

// ClassifyTaxon returns the group of a BirdNET class by its scientific name.
// Unknown names are birds — the model's normal case.
func ClassifyTaxon(scientificName string) TaxonGroup {
	name := strings.TrimSpace(scientificName)
	if g, ok := labelGroups[name]; ok {
		return g
	}
	genus, _, _ := strings.Cut(name, " ")
	if g, ok := genusGroups[genus]; ok {
		return g
	}
	return GroupBird
}

// GroupFilter says which groups are kept. Birds are always kept; human and
// noise classes never.
type GroupFilter struct {
	Mammals    bool
	Insects    bool
	Amphibians bool
}

// GroupFilterFromConfig maps the persisted switches (config runtime) to a
// filter; shared by the worker wiring (main.go) and the web layer.
func GroupFilterFromConfig(rt config.RuntimeConfig) GroupFilter {
	return GroupFilter{
		Mammals:    rt.IncludeMammals,
		Insects:    rt.IncludeInsects,
		Amphibians: rt.IncludeAmphibians,
	}
}

// Keeps reports whether detections of group g are kept under f.
func (f GroupFilter) Keeps(g TaxonGroup) bool {
	switch g {
	case GroupBird:
		return true
	case GroupMammal:
		return f.Mammals
	case GroupInsect:
		return f.Insects
	case GroupAmphibian:
		return f.Amphibians
	default: // human, noise
		return false
	}
}
