package main

// All git subprocess calls live here, and nowhere else. This file talks to
// the world and decides nothing; gate.go decides and touches nothing. All
// path-listing output is NUL-separated (-z) so unicode and exotic filenames
// arrive unquoted.

import (
	"errors"
	"fmt"
	"os/exec"
	"path"
	"strings"
)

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

// resolveBase picks the ref HEAD is checked against: the argument if given,
// else origin's default branch, else a local main/master.
func resolveBase(arg string) (string, error) {
	if arg != "" {
		if strings.Contains(arg, "..") {
			return "", fmt.Errorf("%q looks like a git range — hadr check takes a single base ref (e.g. 'hadr check origin/main') and compares it to HEAD itself", arg)
		}
		if _, err := git("rev-parse", "--verify", "--quiet", arg+"^{commit}"); err != nil {
			return "", fmt.Errorf("base ref %q not found", arg)
		}
		return arg, nil
	}
	if out, err := git("symbolic-ref", "--quiet", "refs/remotes/origin/HEAD"); err == nil {
		return strings.TrimPrefix(strings.TrimSpace(out), "refs/remotes/"), nil
	}
	for _, ref := range []string{"origin/main", "origin/master", "main", "master"} {
		if _, err := git("rev-parse", "--verify", "--quiet", ref+"^{commit}"); err == nil {
			return ref, nil
		}
	}
	return "", errors.New("cannot find a base branch (tried origin/HEAD, origin/main, origin/master, main, master) — pass one: hadr check <base>")
}

func mergeBase(base, head string) (string, error) {
	out, err := git("merge-base", base, head)
	if err != nil {
		return "", fmt.Errorf("no common ancestor between %s and %s (shallow CI clone? fetch full history, e.g. fetch-depth: 0): %w", base, head, err)
	}
	return strings.TrimSpace(out), nil
}

func diffNameStatusRaw(from, to string) (string, error) {
	return git("diff", "--name-status", "-z", from, to)
}

func diffNumstatRaw(from, to string) (string, error) {
	return git("diff", "--numstat", "-z", from, to)
}

// logTrailers returns, per commit in from..to, the values of the given
// trailer key — parsed by git itself, so only real trailer-block lines
// count, and key matching follows git's own rules.
func logTrailers(from, to, key string) ([]CommitTrailers, error) {
	format := "%h%x1f%(trailers:key=" + key + ",valueonly=true)%x1e"
	out, err := git("log", "--format="+format, from+".."+to)
	if err != nil {
		return nil, err
	}
	var commits []CommitTrailers
	for _, entry := range strings.Split(out, "\x1e") {
		hash, block, ok := strings.Cut(strings.TrimSpace(entry), "\x1f")
		if !ok {
			continue
		}
		c := CommitTrailers{Hash: hash}
		for _, line := range strings.Split(block, "\n") {
			if v := strings.TrimSpace(line); v != "" {
				c.Values = append(c.Values, v)
			}
		}
		commits = append(commits, c)
	}
	return commits, nil
}

// showFile returns a file's content at a revision — the range head, not the
// working tree, so check verdicts don't depend on the local checkout.
func showFile(rev, filePath string) (string, error) {
	return git("show", rev+":"+filePath)
}

// treeRecords maps record id → filename for the records dir at a revision.
func treeRecords(rev, dir string) (map[string]string, error) {
	out, err := git("ls-tree", "-z", "--name-only", rev, dir+"/")
	if err != nil {
		return nil, err
	}
	records := make(map[string]string)
	for _, f := range splitNul(out) {
		name := path.Base(f)
		if id := recordID(name); id != "" {
			records[id] = name
		}
	}
	return records, nil
}
