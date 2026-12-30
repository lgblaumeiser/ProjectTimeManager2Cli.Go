// SPDX-FileCopyrightText: 2026 Project Time Manager contributors
// SPDX-License-Identifier: MIT

package config

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// Config contains the CLI settings used by commands and local backend lifecycle.
type Config struct {
	APIURL       string `yaml:"api_url" json:"api_url"`
	Issuer       string `yaml:"issuer" json:"issuer"`
	ClientID     string `yaml:"client_id" json:"client_id"`
	Format       string `yaml:"format" json:"format"`
	BackendImage string `yaml:"backend_image" json:"backend_image"`
	ComposeFile  string `yaml:"compose_file" json:"compose_file"`
	ProjectName  string `yaml:"project_name" json:"project_name"`
}

// Default returns the built-in CLI configuration.
func Default() Config {
	return Config{
		APIURL:      "http://localhost:8080",
		Issuer:      "http://localhost:1411",
		ClientID:    "ptm-cli",
		Format:      "table",
		ProjectName: "ptm",
	}
}

// Load applies built-in defaults, config.yaml values, environment variables,
// and can then be overlaid by explicitly supplied command-line flags.
func Load(path string) (Config, error) {
	cfg := Default()

	if path == "" {
		if home, err := os.UserHomeDir(); err == nil {
			path = filepath.Join(home, ".ptm", "config.yaml")
		}
	} else if strings.HasPrefix(path, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			path = filepath.Join(home, strings.TrimPrefix(path, "~/"))
		}
	}

	if path != "" {
		data, err := os.ReadFile(path)
		if err == nil {
			if err := parseYAML(data, &cfg); err != nil {
				return Config{}, fmt.Errorf("invalid configuration file")
			}
		} else if !os.IsNotExist(err) {
			return Config{}, fmt.Errorf("unable to read configuration file")
		}
	}

	applyEnvironment(&cfg)
	if err := validate(&cfg); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// Override applies explicit command-line values over all lower-precedence settings.
// Empty values leave the corresponding setting unchanged.
func (c Config) Override(flags Config) (Config, error) {
	if flags.APIURL != "" {
		c.APIURL = flags.APIURL
	}
	if flags.Issuer != "" {
		c.Issuer = flags.Issuer
	}
	if flags.ClientID != "" {
		c.ClientID = flags.ClientID
	}
	if flags.Format != "" {
		c.Format = flags.Format
	}
	if flags.BackendImage != "" {
		c.BackendImage = flags.BackendImage
	}
	if flags.ComposeFile != "" {
		c.ComposeFile = flags.ComposeFile
	}
	if flags.ProjectName != "" {
		c.ProjectName = flags.ProjectName
	}
	if err := validate(&c); err != nil {
		return Config{}, err
	}
	return c, nil
}

func applyEnvironment(cfg *Config) {
	if value := os.Getenv("PTM_API_URL"); value != "" {
		cfg.APIURL = value
	}
	if value := os.Getenv("PTM_ISSUER"); value != "" {
		cfg.Issuer = value
	}
	if value := os.Getenv("PTM_CLIENT_ID"); value != "" {
		cfg.ClientID = value
	}
	if value := os.Getenv("PTM_FORMAT"); value != "" {
		cfg.Format = value
	}
	if value := os.Getenv("PTM_BACKEND_IMAGE"); value != "" {
		cfg.BackendImage = value
	}
	if value := os.Getenv("PTM_COMPOSE_FILE"); value != "" {
		cfg.ComposeFile = value
	}
	if value := os.Getenv("PTM_PROJECT"); value != "" {
		cfg.ProjectName = value
	}
}

func validate(cfg *Config) error {
	if cfg.Format != "table" && cfg.Format != "json" {
		return fmt.Errorf("unsupported output format")
	}
	if strings.TrimSpace(cfg.APIURL) == "" {
		return fmt.Errorf("invalid API URL")
	}
	if err := validateAbsoluteHTTPURL(cfg.APIURL); err != nil {
		return fmt.Errorf("invalid API URL")
	}
	if strings.TrimSpace(cfg.Issuer) == "" {
		return fmt.Errorf("invalid issuer")
	}
	if err := validateAbsoluteHTTPURL(cfg.Issuer); err != nil {
		return fmt.Errorf("invalid issuer")
	}
	if strings.TrimSpace(cfg.ClientID) == "" {
		return fmt.Errorf("invalid client ID")
	}
	if strings.TrimSpace(cfg.ProjectName) == "" {
		return fmt.Errorf("invalid project name")
	}
	return nil
}

func validateAbsoluteHTTPURL(raw string) error {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Scheme != "http" && parsed.Scheme != "https" || parsed.Host == "" {
		return fmt.Errorf("invalid URL")
	}
	return nil
}

// parseYAML handles the small top-level scalar subset used by config.yaml.
func parseYAML(data []byte, cfg *Config) error {
	for _, rawLine := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, found := strings.Cut(line, ":")
		if !found {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		value = strings.Trim(value, "\"'")
		if value == "" {
			continue
		}
		switch key {
		case "api_url", "api-url":
			cfg.APIURL = value
		case "issuer":
			cfg.Issuer = value
		case "client_id", "client-id":
			cfg.ClientID = value
		case "format":
			cfg.Format = value
		case "backend_image", "backend-image":
			cfg.BackendImage = value
		case "compose_file", "compose-file":
			cfg.ComposeFile = value
		case "project_name", "project-name", "project":
			cfg.ProjectName = value
		}
	}
	return nil
}
