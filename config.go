package main

import (
	"errors"
	"os"
	"strings"
	"time"
)

type Config struct {
	Listen         string
	APIKey         string
	JellyfinURL    string
	JellyfinAPIKey string
	JellyfinUserID string
	PathMappings   []PathMapping
	RootFolders    []string
	CacheTTL       time.Duration
	Debug          bool
}

type PathMapping struct {
	From string
	To   string
}

func LoadConfig() (Config, error) {
	cfg := Config{
		Listen:         envDefault("JB_LISTEN", ":8988"),
		APIKey:         os.Getenv("JB_API_KEY"),
		JellyfinURL:    strings.TrimRight(os.Getenv("JELLYFIN_URL"), "/"),
		JellyfinAPIKey: os.Getenv("JELLYFIN_API_KEY"),
		JellyfinUserID: os.Getenv("JELLYFIN_USER_ID"),
		PathMappings:   parsePathMappings(os.Getenv("JB_PATH_MAPPINGS")),
		RootFolders:    parseList(os.Getenv("JB_ROOT_FOLDERS")),
		CacheTTL:       2 * time.Minute,
		Debug:          parseBool(os.Getenv("JB_DEBUG")),
	}
	if raw := os.Getenv("JB_CACHE_TTL"); raw != "" {
		if d, err := time.ParseDuration(raw); err == nil {
			cfg.CacheTTL = d
		}
	}
	if cfg.APIKey == "" {
		return cfg, errors.New("JB_API_KEY is required")
	}
	if cfg.JellyfinURL == "" {
		return cfg, errors.New("JELLYFIN_URL is required")
	}
	if cfg.JellyfinAPIKey == "" {
		return cfg, errors.New("JELLYFIN_API_KEY is required")
	}
	return cfg, nil
}

func parseBool(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "yes", "on", "debug":
		return true
	default:
		return false
	}
}

func envDefault(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func parsePathMappings(raw string) []PathMapping {
	var mappings []PathMapping
	for _, part := range strings.Split(raw, ";") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		from, to, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		from = strings.TrimRight(strings.TrimSpace(from), "/")
		to = strings.TrimRight(strings.TrimSpace(to), "/")
		if from != "" && to != "" {
			mappings = append(mappings, PathMapping{From: from, To: to})
		}
	}
	return mappings
}

func parseList(raw string) []string {
	var values []string
	for _, part := range strings.Split(raw, ";") {
		part = strings.TrimSpace(part)
		if part != "" {
			values = append(values, part)
		}
	}
	return values
}
