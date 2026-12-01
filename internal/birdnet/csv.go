package birdnet

import (
	"encoding/csv"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

func parseDetectionsCSV(path, sourceID string, ts time.Time, minConf float64) ([]Detection, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	r := csv.NewReader(f)
	r.FieldsPerRecord = -1
	records, err := r.ReadAll()
	if err != nil {
		return nil, err
	}
	if len(records) == 0 {
		return nil, nil
	}

	head := normalizeHeader(records[0])
	idxSpecies := pickIndex(head, "species", "scientific", "species_name")
	idxCommon := pickIndex(head, "common", "common_name")
	idxConf := pickIndex(head, "confidence", "score")
	if idxSpecies < 0 || idxConf < 0 {
		return nil, errors.New("birdnet csv missing species/confidence columns")
	}

	out := make([]Detection, 0, len(records)-1)
	for _, row := range records[1:] {
		if len(row) <= idxSpecies || len(row) <= idxConf {
			continue
		}
		conf, err := parseConfidence(row[idxConf])
		if err != nil {
			continue
		}
		if conf < minConf {
			continue
		}
		sci, common := splitSpecies(row[idxSpecies])
		if idxCommon >= 0 && idxCommon < len(row) {
			c := strings.TrimSpace(row[idxCommon])
			if c != "" {
				common = c
			}
		}
		if sci == "" && common == "" {
			continue
		}
		out = append(out, Detection{
			CommonName:     common,
			ScientificName: sci,
			Confidence:     conf,
			Timestamp:      ts,
			SourceID:       sourceID,
		})
	}
	return out, nil
}

func normalizeHeader(cols []string) []string {
	n := make([]string, 0, len(cols))
	for _, c := range cols {
		c = strings.ToLower(strings.TrimSpace(c))
		c = strings.ReplaceAll(c, "-", "_")
		c = strings.ReplaceAll(c, " ", "_")
		n = append(n, c)
	}
	return n
}

func pickIndex(cols []string, keys ...string) int {
	for i, c := range cols {
		for _, key := range keys {
			if strings.Contains(c, key) {
				return i
			}
		}
	}
	return -1
}

func parseConfidence(raw string) (float64, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, errors.New("empty confidence")
	}
	raw = strings.ReplaceAll(raw, ",", ".")
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return 0, fmt.Errorf("parse confidence: %w", err)
	}
	return v, nil
}

func splitSpecies(raw string) (scientific, common string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", ""
	}
	parts := strings.SplitN(raw, "_", 2)
	scientific = strings.TrimSpace(parts[0])
	if len(parts) > 1 {
		common = strings.TrimSpace(parts[1])
	}
	return scientific, common
}
