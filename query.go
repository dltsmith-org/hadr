package main

import (
	"fmt"
	"sort"
	"strings"
)

const maxResults = 10

// cmdQuery is naive on purpose: term-count ranking, title hits weighted 5×,
// top 10 with a snippet. Records are few and small — grep-fast beats clever.
func cmdQuery(terms []string) error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	records, err := loadRecords(cfg.Records)
	if err != nil {
		return err
	}

	for i, t := range terms {
		terms[i] = strings.ToLower(t)
	}

	type hit struct {
		rec     Record
		score   int
		snippet string
	}
	var hits []hit
	for _, r := range records {
		title, body := strings.ToLower(r.Title), strings.ToLower(r.Body)
		score := 0
		for _, t := range terms {
			score += 5*strings.Count(title, t) + strings.Count(body, t)
		}
		if score == 0 {
			continue
		}
		hits = append(hits, hit{r, score, snippet(r.Body, terms)})
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].score > hits[j].score })

	if len(hits) == 0 {
		fmt.Println("no records match")
		return nil
	}
	if len(hits) > maxResults {
		hits = hits[:maxResults]
	}
	for _, h := range hits {
		fmt.Printf("%s  %s  [%s]  (score %d)\n", h.rec.ID, h.rec.Title, h.rec.Status, h.score)
		if h.snippet != "" {
			fmt.Printf("      %s\n", h.snippet)
		}
	}
	return nil
}

// snippet returns the first body line containing any term, trimmed for display.
func snippet(body string, terms []string) string {
	for _, line := range strings.Split(body, "\n") {
		lower := strings.ToLower(line)
		for _, t := range terms {
			if strings.Contains(lower, t) {
				s := strings.TrimSpace(strings.TrimLeft(line, "#- *"))
				if r := []rune(s); len(r) > 100 {
					s = string(r[:100]) + "…" // rune-wise: never split UTF-8 mid-character
				}
				return s
			}
		}
	}
	return ""
}
