package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

const (
	appsTTL    = 24 * time.Hour
	reviewsTTL = 6 * time.Hour
	ratingsTTL = 24 * time.Hour
)

type appsCache struct {
	FetchedAt time.Time `json:"fetchedAt"`
	Apps      []App     `json:"apps"`
}

type reviewsCache struct {
	FetchedAt time.Time `json:"fetchedAt"`
	Reviews   []Review  `json:"reviews"`
}

type ratingsCache struct {
	FetchedAt time.Time `json:"fetchedAt"`
	Ratings   *Ratings  `json:"ratings"`
}

func cacheDir() string {
	if d := os.Getenv("ASCREVIEW_CACHE_DIR"); d != "" {
		return d
	}
	base, err := os.UserCacheDir()
	if err != nil {
		base = os.TempDir()
	}
	return filepath.Join(base, "ascreview")
}

func readCache(name string, v any) bool {
	b, err := os.ReadFile(filepath.Join(cacheDir(), name))
	if err != nil {
		return false
	}
	return json.Unmarshal(b, v) == nil
}

func writeCache(name string, v any) error {
	dir := cacheDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	tmp := filepath.Join(dir, name+".tmp")
	// WriteFile keeps the mode of an existing file, so a leftover from an older version would stay world-readable.
	os.Remove(tmp)
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, name))
}

// Caches written by earlier versions were world-readable; they hold customer reviews.
func tightenCachePermissions() {
	dir := cacheDir()
	if os.Chmod(dir, 0o700) != nil {
		return
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	for _, f := range files {
		os.Chmod(f, 0o600)
	}
}

func fresh(t time.Time, ttl time.Duration) bool {
	return !t.IsZero() && time.Since(t) < ttl
}
