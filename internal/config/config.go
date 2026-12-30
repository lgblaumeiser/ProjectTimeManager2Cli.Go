// SPDX-FileCopyrightText: 2026 Project Time Manager contributors
// SPDX-License-Identifier: MIT

package config

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Config contains the CLI settings used by commands and local backend lifecycle.
type Config struct {
	APIURL                string   `yaml:"api_url" json:"api_url"`
	Issuer                string   `yaml:"issuer" json:"issuer"`
	ClientID              string   `yaml:"client_id" json:"client_id"`
	AuthorizationEndpoint string   `yaml:"authorization_endpoint" json:"authorization_endpoint"`
	TokenEndpoint         string   `yaml:"token_endpoint" json:"token_endpoint"`
	RedirectURI           string   `yaml:"redirect_uri" json:"redirect_uri"`
	Audience              string   `yaml:"audience" json:"audience"`
	Scopes                []string `yaml:"scopes" json:"scopes"`
	CallbackPort          int      `yaml:"callback_port" json:"callback_port"`
	Format                string   `yaml:"format" json:"format"`
	BackendImage          string   `yaml:"backend_image" json:"backend_image"`
	ComposeFile           string   `yaml:"compose_file" json:"compose_file"`
	ProjectName           string   `yaml:"project_name" json:"project_name"`
	JWKSURL               string   `yaml:"jwks_url" json:"jwks_url"`
}

// Default returns the built-in CLI configuration.
func Default() Config {
	return Config{
		APIURL:       "http://localhost:8080",
		Issuer:       "http://localhost:1411",
		ClientID:     "ptm-cli",
		RedirectURI:  "http://127.0.0.1:37623/callback",
		Scopes:       []string{"openid", "offline_access", "ptm:access"},
		CallbackPort: 37623,
		Format:       "table",
		ProjectName:  "ptm",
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
	if flags.AuthorizationEndpoint != "" {
		c.AuthorizationEndpoint = flags.AuthorizationEndpoint
	}
	if flags.TokenEndpoint != "" {
		c.TokenEndpoint = flags.TokenEndpoint
	}
	if flags.RedirectURI != "" {
		c.RedirectURI = flags.RedirectURI
	}
	if flags.Audience != "" {
		c.Audience = flags.Audience
	}
	if flags.JWKSURL != "" {
		c.JWKSURL = flags.JWKSURL
	}
	if len(flags.Scopes) > 0 {
		c.Scopes = append([]string(nil), flags.Scopes...)
	}
	if flags.CallbackPort != 0 {
		c.CallbackPort = flags.CallbackPort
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
	if value := os.Getenv("PTM_AUTHORIZATION_ENDPOINT"); value != "" {
		cfg.AuthorizationEndpoint = value
	}
	if value := os.Getenv("PTM_TOKEN_ENDPOINT"); value != "" {
		cfg.TokenEndpoint = value
	}
	if value := os.Getenv("PTM_REDIRECT_URI"); value != "" {
		cfg.RedirectURI = value
	}
	if value := os.Getenv("PTM_CALLBACK_PORT"); value != "" {
		if port, err := strconv.Atoi(value); err == nil {
			cfg.CallbackPort = port
		}
	}
	if value := os.Getenv("PTM_JWKS_URL"); value != "" {
		cfg.JWKSURL = value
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
	if cfg.CallbackPort == 0 {
		cfg.CallbackPort = 37623
	}
	if strings.TrimSpace(cfg.RedirectURI) == "" {
		cfg.RedirectURI = fmt.Sprintf("http://127.0.0.1:%d/callback", cfg.CallbackPort)
	}
	redirect, err := url.Parse(cfg.RedirectURI)
	if err != nil || redirect.Scheme != "http" || redirect.Host == "" {
		return fmt.Errorf("invalid redirect URI")
	}
	host := strings.ToLower(redirect.Hostname())
	if host != "localhost" && host != "127.0.0.1" && host != "::1" {
		return fmt.Errorf("redirect URI must use a loopback host")
	}
	port, err := strconv.Atoi(redirect.Port())
	if err != nil || redirect.Port() == "" {
		return fmt.Errorf("redirect URI must include a callback port")
	}
	if port != cfg.CallbackPort {
		return fmt.Errorf("redirect URI port does not match callback port")
	}
	if strings.TrimSpace(cfg.JWKSURL) != "" {
		if err := validateAbsoluteHTTPURL(cfg.JWKSURL); err != nil {
			return fmt.Errorf("invalid JWKS URL")
		}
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
		case "authorization_endpoint", "authorization-endpoint":
			cfg.AuthorizationEndpoint = value
		case "token_endpoint", "token-endpoint":
			cfg.TokenEndpoint = value
		case "redirect_uri", "redirect-uri":
			cfg.RedirectURI = value
		case "audience":
			cfg.Audience = value
		case "callback_port", "callback-port":
			if port, err := strconv.Atoi(value); err == nil {
				cfg.CallbackPort = port
			}
		case "scopes":
			cfg.Scopes = strings.Fields(strings.ReplaceAll(value, ",", " "))
		case "jwks_url", "jwks-url":
			cfg.JWKSURL = value
		}
	}
	return nil
}
