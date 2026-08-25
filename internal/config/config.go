package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"

	"github.com/martinbundschuh/cliradio/internal/core"
)

const maxHistory = 60

// Config hält alle persistenten Einstellungen.
type Config struct {
	Volume     float64      `json:"volume"`
	VisMode    int          `json:"vis_mode"`
	Favorites  []core.Track `json:"favorites"`
	History    []core.Track `json:"history"`
	AudioOut   string       `json:"audio_out,omitempty"` // ffmpeg-Ausgabegerät, leer = automatisch
	LastTrack  *core.Track  `json:"last_track,omitempty"`
	SearchLang string       `json:"search_lang,omitempty"`

	mu   sync.Mutex
	path string
}

// Dir liefert das Konfigurationsverzeichnis (~/.config/cliradio).
func Dir() string {
	if d := os.Getenv("CLIRADIO_CONFIG_DIR"); d != "" {
		return d
	}
	base, err := os.UserConfigDir()
	if err != nil || base == "" {
		home, _ := os.UserHomeDir()
		base = filepath.Join(home, ".config")
	}
	return filepath.Join(base, "cliradio")
}

// DownloadDir liefert das Zielverzeichnis für MP3-Downloads (~/Music/CLIRadio).
func DownloadDir() string {
	if d := os.Getenv("CLIRADIO_DOWNLOAD_DIR"); d != "" {
		return d
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return "CLIRadio"
	}
	return filepath.Join(home, "Music", "CLIRadio")
}

// VideoDownloadDir liefert das Zielverzeichnis für Video-Downloads (~/Videos/CLIRadio).
func VideoDownloadDir() string {
	if d := os.Getenv("CLIRADIO_VIDEO_DIR"); d != "" {
		return d
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return "CLIRadio"
	}
	return filepath.Join(home, "Videos", "CLIRadio")
}

// Load liest die Konfiguration oder legt Standardwerte an.
func Load() *Config {
	dir := Dir()
	path := filepath.Join(dir, "config.json")
	c := &Config{Volume: 0.8, path: path}

	data, err := os.ReadFile(path)
	if err == nil {
		_ = json.Unmarshal(data, c)
		c.path = path
	}
	if c.Volume <= 0 || c.Volume > 2 {
		c.Volume = 0.8
	}
	if c.VisMode < 0 {
		c.VisMode = 0
	}
	return c
}

// Save schreibt die Konfiguration atomar auf die Platte.
func (c *Config) Save() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if err := os.MkdirAll(filepath.Dir(c.path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	tmp := c.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, c.path)
}

// IsFavorite prüft, ob ein Track als Favorit gespeichert ist.
func (c *Config) IsFavorite(t core.Track) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, f := range c.Favorites {
		if f.Same(t) {
			return true
		}
	}
	return false
}

// ToggleFavorite fügt einen Track hinzu oder entfernt ihn. Gibt true zurück,
// wenn der Track danach Favorit ist.
func (c *Config) ToggleFavorite(t core.Track) bool {
	c.mu.Lock()
	for i, f := range c.Favorites {
		if f.Same(t) {
			c.Favorites = append(c.Favorites[:i], c.Favorites[i+1:]...)
			c.mu.Unlock()
			_ = c.Save()
			return false
		}
	}
	c.Favorites = append(c.Favorites, t)
	c.mu.Unlock()
	_ = c.Save()
	return true
}

// RemoveFavoriteAt entfernt den Favoriten an Position i.
func (c *Config) RemoveFavoriteAt(i int) {
	c.mu.Lock()
	if i >= 0 && i < len(c.Favorites) {
		c.Favorites = append(c.Favorites[:i], c.Favorites[i+1:]...)
	}
	c.mu.Unlock()
	_ = c.Save()
}

// AddHistory schiebt einen Track an den Anfang des Verlaufs.
func (c *Config) AddHistory(t core.Track) {
	c.mu.Lock()
	out := make([]core.Track, 0, len(c.History)+1)
	out = append(out, t)
	for _, h := range c.History {
		if h.Same(t) {
			continue
		}
		out = append(out, h)
		if len(out) >= maxHistory {
			break
		}
	}
	c.History = out
	tc := t
	c.LastTrack = &tc
	c.mu.Unlock()
	_ = c.Save()
}

// ClearHistory leert den Verlauf.
func (c *Config) ClearHistory() {
	c.mu.Lock()
	c.History = nil
	c.mu.Unlock()
	_ = c.Save()
}

// Snapshot liefert Kopien von Favoriten und Verlauf.
func (c *Config) Snapshot() (favs, hist []core.Track) {
	c.mu.Lock()
	defer c.mu.Unlock()
	favs = append(favs, c.Favorites...)
	hist = append(hist, c.History...)
	return
}
