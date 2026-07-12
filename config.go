package main

import (
	"fmt"
	"os"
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

// Exempt paths never count toward triggers (but never hide the records
// directory itself — check.go reads the raw diff for that).
type Exempt struct {
	Paths []string `yaml:"paths"`
}

func loadConfig() (Config, error) {
	raw, err := os.ReadFile(configFile)
	if os.IsNotExist(err) {
		return Config{}, fmt.Errorf("no %s here — run 'hadr init' first", configFile)
	}
	if err != nil {
		return Config{}, err
	}

	var cfg Config
	if err := yaml.Unmarshal(raw, &cfg); err != nil {
		return Config{}, fmt.Errorf("parsing %s: %w", configFile, err)
	}
	if cfg.Records == "" {
		cfg.Records = "decisions"
	}
	cfg.Records = strings.TrimSuffix(cfg.Records, "/")
	if cfg.Trailer == "" {
		cfg.Trailer = "Decision"
	}
	return cfg, nil
}
