package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

const configFile = "hadr.yaml"

// Config is the one YAML that rules everything (hadr.yaml at the repo root).
type Config struct {
	Version  int      `yaml:"version"`
	Records  string   `yaml:"records"`
	Trailer  string   `yaml:"trailer"`
	Triggers Triggers `yaml:"triggers"`
	Exempt   Exempt   `yaml:"exempt"`
}

// Triggers decide when a diff is decision-shaped: any changed file matching
// Paths, or a diff exceeding Size, must carry a record or a trailer.
type Triggers struct {
	Paths []string `yaml:"paths"`
	Size  Size     `yaml:"size"`
}

// Size limits; a zero value disables that limit.
type Size struct {
	Files int `yaml:"files"`
	Lines int `yaml:"lines"`
}

// Exempt paths never count toward triggers. Decision records are handled by
// their own rules regardless of exemptions (see check.go).
type Exempt struct {
	Paths []string `yaml:"paths"`
}

const defaultConfig = `version: 1

# Where decision records live, and the git trailer that links implementing
# commits to them (e.g. "Decision: 0042" in a commit message).
records: decisions/
trailer: Decision

# A change is decision-shaped — and must carry a filled-in record or a valid
# trailer to pass 'hadr check' — when any changed file matches triggers.paths,
# or the diff exceeds triggers.size. Zero disables a size limit.
triggers:
  paths: []          # e.g. ["src/domain/**", "infra/**", "**/values*.yaml"]
  size: { files: 15, lines: 500 }

# Changes only touching these paths never trigger the gate. Decision records
# follow their own rules regardless: adding one satisfies the gate, deleting
# or renaming one always fails it.
exempt:
  paths: ["**/*.md"]
`

// loadConfig finds hadr.yaml by walking up from the current directory (git
// diff paths are repo-root-relative, so hadr must run at the root — it
// chdirs there as a side effect). Parsing is strict: an unknown key is an
// error, so a typo like "trigers:" cannot silently disable the gate.
func loadConfig() (Config, error) {
	dir, err := os.Getwd()
	if err != nil {
		return Config{}, err
	}
	for {
		if _, statErr := os.Stat(filepath.Join(dir, configFile)); statErr == nil {
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return Config{}, fmt.Errorf("no %s found here or in any parent directory — run 'hadr init' at the repo root", configFile)
		}
		dir = parent
	}
	if err := os.Chdir(dir); err != nil {
		return Config{}, err
	}

	raw, err := os.ReadFile(configFile)
	if err != nil {
		return Config{}, err
	}
	var cfg Config
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	dec.KnownFields(true)
	if err := dec.Decode(&cfg); err != nil && !errors.Is(err, io.EOF) {
		return Config{}, fmt.Errorf("parsing %s: %w", configFile, err)
	}

	if cfg.Records == "" {
		cfg.Records = "decisions"
	}
	cfg.Records = path.Clean(strings.TrimSuffix(cfg.Records, "/"))
	if path.IsAbs(cfg.Records) || cfg.Records == "." || strings.HasPrefix(cfg.Records, "..") {
		return Config{}, fmt.Errorf("records must name a directory inside the repo, got %q", cfg.Records)
	}
	if cfg.Trailer == "" {
		cfg.Trailer = "Decision"
	}
	if !validTrailerKey(cfg.Trailer) {
		return Config{}, fmt.Errorf("trailer must be letters and hyphens (no colon), got %q", cfg.Trailer)
	}
	for _, pat := range cfg.Triggers.Paths {
		if !validGlob(pat) {
			return Config{}, fmt.Errorf("malformed triggers.paths pattern %q", pat)
		}
	}
	for _, pat := range cfg.Exempt.Paths {
		if !validGlob(pat) {
			return Config{}, fmt.Errorf("malformed exempt.paths pattern %q", pat)
		}
	}
	return cfg, nil
}
