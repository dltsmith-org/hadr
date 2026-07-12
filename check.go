package main

import (
	"errors"
	"fmt"
)

// cmdCheck is the gate. HEAD is compared to its merge-base with a base
// branch, so only this branch's own work is judged: file triggers read the
// merge-base diff, trailers are read from this branch's commits only. A
// decision-shaped change passes by adding a filled-in decision record, or by
// carrying a valid Decision trailer.
func cmdCheck(baseArg string) error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	base, err := resolveBase(baseArg)
	if err != nil {
		return err
	}
	mb, err := mergeBase(base, "HEAD")
	if err != nil {
		return err
	}

	rawStatus, err := diffNameStatusRaw(mb, "HEAD")
	if err != nil {
		return err
	}
	changes := parseNameStatusZ(rawStatus)

	fmt.Printf("hadr check: HEAD vs %s (merge-base %.7s)\n", base, mb)
	fmt.Printf("  triggers: paths=%v size={files:%d lines:%d}\n",
		cfg.Triggers.Paths, cfg.Triggers.Size.Files, cfg.Triggers.Size.Lines)
	if len(changes) == 0 {
		fmt.Println("  pass — no changes")
		return nil
	}

	// Partition the diff: record files are judged by their own rules and
	// never count toward triggers; exempt paths never trigger.
	var relevant []string
	var recordChanges []FileChange
	for _, c := range changes {
		if underDir(c.Path, cfg.Records) || underDir(c.OldPath, cfg.Records) {
			recordChanges = append(recordChanges, c)
			continue
		}
		if !matchAny(cfg.Exempt.Paths, c.Path) {
			relevant = append(relevant, c.Path)
		}
	}

	// Records are immutable history: destroying one is a problem in any
	// diff, decision-shaped or not.
	var satisfied, problems []string
	for _, c := range recordChanges {
		switch c.Status {
		case 'D':
			problems = append(problems, fmt.Sprintf("deletes %s — records are immutable; add a superseding record instead", c.Path))
		case 'R':
			problems = append(problems, fmt.Sprintf("renames %s to %s — record ids and filenames are permanent", c.OldPath, c.Path))
		}
	}

	if hasAdded(recordChanges) {
		// Id collisions are checked against the base tip: that is what the
		// merge will land on when parallel branches mint the same next id.
		baseRecords, err := treeRecords(base, cfg.Records)
		if err != nil {
			return err
		}
		contents := make(map[string]string)
		for _, c := range recordChanges {
			if c.Status == 'A' {
				body, err := showFile("HEAD", c.Path)
				if err != nil {
					return err
				}
				contents[c.Path] = body
			}
		}
		s, p := evaluateAddedRecords(recordChanges, baseRecords, contents)
		satisfied, problems = append(satisfied, s...), append(problems, p...)
	}

	trigger, err := triggerReason(cfg, relevant, mb)
	if err != nil {
		return err
	}
	if trigger == "" && len(problems) == 0 {
		fmt.Printf("  pass — not decision-shaped (%d files, no trigger matched)\n", len(changes))
		return nil
	}
	if trigger == "" {
		trigger = "the change rewrites decision records"
	}
	fmt.Printf("  decision-shaped: %s\n", trigger)

	trailers, err := logTrailers(mb, "HEAD", cfg.Trailer)
	if err != nil {
		return err
	}
	headRecords, err := treeRecords("HEAD", cfg.Records)
	if err != nil {
		return err
	}
	s, p := evaluateTrailers(trailers, cfg.Trailer, headRecords, cfg.Records)
	satisfied, problems = append(satisfied, s...), append(problems, p...)

	if len(problems) == 0 && len(satisfied) > 0 {
		fmt.Println("  pass — satisfied by:")
		for _, line := range satisfied {
			fmt.Printf("    %s\n", line)
		}
		return nil
	}

	fmt.Println("\nhadr check: FAIL — decision-shaped change with no decision record")
	for _, p := range problems {
		fmt.Printf("  problem: %s\n", p)
	}
	fmt.Printf(`
  to pass, do one of:
    record the decision   hadr new "<title>", fill Context and Decision, commit it with this change
    link a record         git commit --allow-empty -m "decision link" -m "%[1]s: 0042"
    escape hatch          git commit --allow-empty -m "decision link" -m "%[1]s: none — <why this needs no record>"
`, cfg.Trailer)
	return errors.New("decision-shaped change with no decision record")
}

// triggerReason reports why the change is decision-shaped, or "" if it
// isn't. Path triggers are checked first so the message names the file; the
// line count costs an extra git call, so it runs last and lazily.
func triggerReason(cfg Config, files []string, mb string) (string, error) {
	if f, pat, ok := pathTrigger(cfg.Triggers.Paths, files); ok {
		return fmt.Sprintf("%s matches trigger path %q", f, pat), nil
	}
	if n := cfg.Triggers.Size.Files; n > 0 && len(files) > n {
		return fmt.Sprintf("%d files changed (limit %d)", len(files), n), nil
	}
	if n := cfg.Triggers.Size.Lines; n > 0 && len(files) > 0 {
		raw, err := diffNumstatRaw(mb, "HEAD")
		if err != nil {
			return "", err
		}
		perFile := parseNumstatZ(raw)
		total := 0
		for _, f := range files {
			total += perFile[f]
		}
		if total > n {
			return fmt.Sprintf("%d lines changed (limit %d)", total, n), nil
		}
	}
	return "", nil
}
