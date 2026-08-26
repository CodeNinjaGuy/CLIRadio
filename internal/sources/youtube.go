package sources

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/martinbundschuh/cliradio/internal/core"
)

// ErrNoYtDlp wird gemeldet, wenn yt-dlp fehlt.
var ErrNoYtDlp = errors.New("yt-dlp wurde nicht gefunden – bitte installieren (macOS: brew install yt-dlp)")

// HasYtDlp prüft, ob yt-dlp verfügbar ist.
func HasYtDlp() bool {
	_, err := exec.LookPath("yt-dlp")
	return err == nil
}

type ytEntry struct {
	ID        string  `json:"id"`
	Title     string  `json:"title"`
	URL       string  `json:"url"`
	WebpageU  string  `json:"webpage_url"`
	Uploader  string  `json:"uploader"`
	Channel   string  `json:"channel"`
	Duration  float64 `json:"duration"`
	IsLive    bool    `json:"is_live"`
	LiveState string  `json:"live_status"`
}

func (e ytEntry) toTrack() core.Track {
	u := e.WebpageU
	if u == "" {
		if strings.HasPrefix(e.URL, "http") {
			u = e.URL
		} else if e.ID != "" {
			u = "https://www.youtube.com/watch?v=" + e.ID
		}
	}
	up := e.Uploader
	if up == "" {
		up = e.Channel
	}
	dur := int(e.Duration)
	if e.IsLive || e.LiveState == "is_live" {
		dur = 0
	}
	return core.Track{
		Kind:     core.KindYouTube,
		Name:     strings.TrimSpace(e.Title),
		URL:      u,
		Uploader: up,
		Duration: dur,
	}
}

// runYtDlpJSON führt yt-dlp aus und liest zeilenweise JSON-Objekte.
func runYtDlpJSON(ctx context.Context, args ...string) ([]core.Track, error) {
	if !HasYtDlp() {
		return nil, ErrNoYtDlp
	}
	cmd := exec.CommandContext(ctx, "yt-dlp", args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	out, err := cmd.Output()
	if err != nil && len(out) == 0 {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		if len(msg) > 220 {
			msg = msg[:220] + "…"
		}
		return nil, fmt.Errorf("yt-dlp: %s", msg)
	}

	var tracks []core.Track
	sc := bufio.NewScanner(bytes.NewReader(out))
	sc.Buffer(make([]byte, 0, 1<<20), 16<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || line[0] != '{' {
			continue
		}
		var e ytEntry
		if json.Unmarshal([]byte(line), &e) != nil {
			continue
		}
		t := e.toTrack()
		if t.Name == "" || t.URL == "" {
			continue
		}
		tracks = append(tracks, t)
	}
	return tracks, nil
}

// SearchYouTube sucht Titel auf YouTube.
func SearchYouTube(ctx context.Context, query string, limit int) ([]core.Track, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, errors.New("leere Suchanfrage")
	}
	if limit <= 0 {
		limit = 25
	}
	return runYtDlpJSON(ctx,
		"--flat-playlist", "--dump-json", "--no-warnings", "--ignore-errors",
		"--extractor-args", "youtubetab:approximate_date",
		fmt.Sprintf("ytsearch%d:%s", limit, query),
	)
}

// ExpandPlaylist löst eine YouTube-Playlist oder -URL in Einzeltitel auf.
func ExpandPlaylist(ctx context.Context, rawURL string) ([]core.Track, error) {
	return runYtDlpJSON(ctx,
		"--flat-playlist", "--dump-json", "--no-warnings", "--ignore-errors",
		"--playlist-end", "200",
		rawURL,
	)
}

// IsYouTubeURL erkennt YouTube-Links.
func IsYouTubeURL(s string) bool {
	s = strings.ToLower(s)
	return strings.Contains(s, "youtube.com/") || strings.Contains(s, "youtu.be/") ||
		strings.Contains(s, "music.youtube.com")
}

// IsPlaylistURL erkennt Playlist-Links.
func IsPlaylistURL(s string) bool {
	l := strings.ToLower(s)
	return IsYouTubeURL(l) && (strings.Contains(l, "list=") || strings.Contains(l, "/playlist"))
}

// IsInstagramURL erkennt Instagram-Links (Posts, Reels, IGTV). Wiedergabe
// und Download laufen über dieselben yt-dlp-Kommandos wie bei YouTube.
func IsInstagramURL(s string) bool {
	l := strings.ToLower(s)
	return strings.Contains(l, "instagram.com/") || strings.Contains(l, "instagr.am/")
}

// DownloadMP3 lädt ein YouTube-Video als MP3 nach outDir herunter und gibt
// den Pfad der fertigen Datei zurück.
func DownloadMP3(ctx context.Context, watchURL, outDir string) (string, error) {
	if !HasYtDlp() {
		return "", ErrNoYtDlp
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return "", err
	}

	cmd := exec.CommandContext(ctx, "yt-dlp",
		"-x", "--audio-format", "mp3", "--audio-quality", "0",
		"--no-playlist", "--no-warnings",
		"-o", filepath.Join(outDir, "%(title)s.%(ext)s"),
		"--print", "after_move:filepath",
		watchURL,
	)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	out, err := cmd.Output()
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		if len(msg) > 220 {
			msg = msg[:220] + "…"
		}
		return "", fmt.Errorf("yt-dlp: %s", msg)
	}

	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	path := strings.TrimSpace(lines[len(lines)-1])
	if path == "" {
		return "", errors.New("yt-dlp hat keinen Dateipfad gemeldet")
	}
	return path, nil
}

// DownloadVideo lädt ein YouTube-Video in der gewünschten Qualität (als
// yt-dlp-Formatauswahl, z. B. "bestvideo[height<=720]+bestaudio/best") nach
// outDir herunter und gibt den Pfad der fertigen Datei zurück.
func DownloadVideo(ctx context.Context, watchURL, outDir, format string) (string, error) {
	if !HasYtDlp() {
		return "", ErrNoYtDlp
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return "", err
	}

	cmd := exec.CommandContext(ctx, "yt-dlp",
		"-f", format, "--merge-output-format", "mp4",
		"--no-playlist", "--no-warnings",
		"-o", filepath.Join(outDir, "%(title)s.%(ext)s"),
		"--print", "after_move:filepath",
		watchURL,
	)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	out, err := cmd.Output()
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		if len(msg) > 220 {
			msg = msg[:220] + "…"
		}
		return "", fmt.Errorf("yt-dlp: %s", msg)
	}

	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	path := strings.TrimSpace(lines[len(lines)-1])
	if path == "" {
		return "", errors.New("yt-dlp hat keinen Dateipfad gemeldet")
	}
	return path, nil
}

// YouTubeFeeder liefert das Kommando, das die Audiodaten eines Videos nach
// stdout schreibt. ffmpeg liest daraus – das ist stabiler als eine direkte
// (kurzlebige) googlevideo-URL.
func YouTubeFeeder(watchURL string) []string {
	return []string{
		"yt-dlp",
		"-f", "bestaudio[acodec=opus]/bestaudio/best",
		"--no-playlist", "--no-part", "--quiet", "--no-warnings",
		"--retries", "5", "--fragment-retries", "10",
		"-o", "-",
		watchURL,
	}
}
