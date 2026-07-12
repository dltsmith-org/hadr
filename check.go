package main

import (
	"errors"
	"fmt"
	"os/exec"
	"path"
	"path/filepath"
	"strconv"
	"strings"
)

// cmdCheck is the gate. A range is decision-shaped when any non-exempt
// changed file matches a trigger path, or the diff exceeds the size limits.
// A decision-shaped range passes only if it touches the records directory,
// or a commit in the range carries a valid Decision trailer.
func cmdCheck(gitRange string) error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}

	files, err := gitLines("diff", "--name-only", gitRange)
	if err != nil {
		return err
	}
	if len(files) == 0 {
		fmt.Println("hadr check: pass — empty diff")
		return nil
	}

	// Records are checked against the raw diff, before exemptions: a blanket
	// "**/*.md" exemption must not hide the decision records themselves.
	touchesRecords := false
	var relevant []string
	for _, f := range files {
		if f == cfg.Records || strings.HasPrefix(f, cfg.Records+"/") {
			touchesRecords = true
			continue
		}
		if !matchAny(cfg.Exempt.Paths, f) {
			relevant = append(relevant, f)
		}
	}

	trigger, err := triggered(cfg, relevant, gitRange)
	if err != nil {
		return err
	}
	if trigger == "" {
		fmt.Printf("hadr check: pass — not decision-shaped (%d files, no trigger matched)\n", len(files))
		return nil
	}

	if touchesRecords {
		fmt.Printf("hadr check: pass — %s; range updates %s/\n", trigger, cfg.Records)
		return nil
	}

	satisfied, problems, err := scanTrailers(cfg, gitRange)
	if err != nil {
		return err
	}
	if len(problems) == 0 && len(satisfied) > 0 {
		fmt.Printf("hadr check: pass — %s; satisfied by:\n", trigger)
		for _, s := range satisfied {
			fmt.Printf("  %s\n", s)
		}
		return nil
	}

	fmt.Printf("hadr check: FAIL — decision-shaped change with no decision record\n\n")
	fmt.Printf("  trigger: %s\n\n", trigger)
	for _, p := range problems {
		fmt.Printf("  problem: %s\n", p)
	}
	if len(problems) > 0 {
		fmt.Println()
	}
	fmt.Printf(`  to pass, do one of:
    record the decision   hadr new "<title>", fill it in, commit it with this change
    link a record         commit trailer "%[1]s: 0042"
    escape hatch          commit trailer "%[1]s: none — <why this needs no record>"
`, cfg.Trailer)
	return errors.New("check failed")
}

// triggered reports why the change is decision-shaped, or "" if it isn't.
// Path triggers are checked before size so the message names the file.
func triggered(cfg Config, files []string, gitRange string) (string, error) {
	for _, f := range files {
		for _, pat := range cfg.Triggers.Paths {
			if matchGlob(pat, f) {
				return fmt.Sprintf("%s matches trigger path %q", f, pat), nil
			}
		}
	}
	if n := cfg.Triggers.Size.Files; n > 0 && len(files) > n {
		return fmt.Sprintf("%d files changed (limit %d)", len(files), n), nil
	}
	if n := cfg.Triggers.Size.Lines; n > 0 && len(files) > 0 {
		lines, err := diffLines(gitRange, files)
		if err != nil {
			return "", err
		}
		if lines > n {
			return fmt.Sprintf("%d lines changed (limit %d)", lines, n), nil
		}
	}
	return "", nil
}

// scanTrailers collects valid trailer lines ("satisfied") and invalid ones
// ("problems") from every commit message in the range. Any problem fails the
// gate: the trailer log is calibration data, so bad values must not rot it.
func scanTrailers(cfg Config, gitRange string) (satisfied, problems []string, err error) {
	out, err := git("log", "--format=%h%x1f%B%x1e", gitRange)
	if err != nil {
		return nil, nil, err
	}
	for _, entry := range strings.Split(out, "\x1e") {
		hash, body, ok := strings.Cut(strings.TrimSpace(entry), "\x1f")
		if !ok {
			continue
		}
		for _, line := range strings.Split(body, "\n") {
			value, ok := strings.CutPrefix(line, cfg.Trailer+":")
			if !ok {
				continue
			}
			id, escaped, err := parseTrailerValue(value)
			switch {
			case err != nil:
				problems = append(problems, fmt.Sprintf("commit %s: %v", hash, err))
			case escaped:
				satisfied = append(satisfied, fmt.Sprintf("commit %s: %s:%s (escape hatch)", hash, cfg.Trailer, value))
			case !recordExists(cfg.Records, id):
				problems = append(problems, fmt.Sprintf("commit %s: trailer references record %s, which does not exist in %s/", hash, id, cfg.Records))
			default:
				satisfied = append(satisfied, fmt.Sprintf("commit %s: %s: %s", hash, cfg.Trailer, id))
			}
		}
	}
	return satisfied, problems, nil
}

// parseTrailerValue classifies a Decision trailer value: a record id like
// "0042" (returned zero-padded), or the escape hatch "none — <reason>".
func parseTrailerValue(v string) (id string, escaped bool, err error) {
	v = strings.TrimSpace(v)
	if rest, ok := strings.CutPrefix(v, "none"); ok {
		if strings.TrimLeft(rest, " \t:—–-") == "" {
			return "", false, errors.New(`the escape hatch needs a logged reason: "none — <why>"`)
		}
		return "", true, nil
	}
	if n, aerr := strconv.Atoi(v); aerr == nil && n > 0 {
		return fmt.Sprintf("%04d", n), false, nil
	}
	return "", false, fmt.Errorf(`unrecognized trailer value %q (want a record id like 0042, or "none — <reason>")`, v)
}

func recordExists(dir, id string) bool {
	matches, _ := filepath.Glob(filepath.Join(dir, id+"-*.md"))
	return len(matches) > 0
}

// diffLines sums added+deleted lines for the given files (binary files,
// which numstat reports as "-", count zero).
func diffLines(gitRange string, files []string) (int, error) {
	counted := make(map[string]bool, len(files))
	for _, f := range files {
		counted[f] = true
	}
	rows, err := gitLines("diff", "--numstat", gitRange)
	if err != nil {
		return 0, err
	}
	total := 0
	for _, row := range rows {
		parts := strings.SplitN(row, "\t", 3)
		if len(parts) != 3 || !counted[parts[2]] {
			continue
		}
		added, _ := strconv.Atoi(parts[0])
		deleted, _ := strconv.Atoi(parts[1])
		total += added + deleted
	}
	return total, nil
}

// matchGlob supports the three shapes hadr.yaml needs and nothing else:
// "dir/**" matches everything under dir, "**/name" matches by basename at
// any depth (name may use *), anything else is a plain path.Match pattern.
func matchGlob(pattern, p string) bool {
	if prefix, ok := strings.CutSuffix(pattern, "/**"); ok {
		return p == prefix || strings.HasPrefix(p, prefix+"/")
	}
	if base, ok := strings.CutPrefix(pattern, "**/"); ok {
		matched, _ := path.Match(base, path.Base(p))
		return matched
	}
	matched, _ := path.Match(pattern, p)
	return matched
}

func matchAny(patterns []string, p string) bool {
	for _, pat := range patterns {
		if matchGlob(pat, p) {
			return true
		}
	}
	return false
}

func git(args ...string) (string, error) {
	out, err := exec.Command("git", args...).Output()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && len(exitErr.Stderr) > 0 {
			return "", fmt.Errorf("git %s: %s", args[0], strings.TrimSpace(string(exitErr.Stderr)))
		}
		return "", fmt.Errorf("git %s: %w", args[0], err)
	}
	return string(out), nil
}

func gitLines(args ...string) ([]string, error) {
	out, err := git(args...)
	if err != nil {
		return nil, err
	}
	var lines []string
	for _, l := range strings.Split(out, "\n") {
		if l != "" {
			lines = append(lines, l)
		}
	}
	return lines, nil
}
