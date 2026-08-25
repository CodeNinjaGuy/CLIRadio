package ui

import (
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"github.com/martinbundschuh/cliradio/internal/audio"
	"github.com/martinbundschuh/cliradio/internal/config"
	"github.com/martinbundschuh/cliradio/internal/core"
)

// writeWav erzeugt ein musikähnliches Testsignal (Bass, Akkord, Hi-Hat-Rauschen).
func writeWav(t *testing.T, seconds int) string {
	t.Helper()
	const sr = 44100
	n := sr * seconds
	data := make([]byte, 0, n*4+64)

	seed := uint32(12345)
	rnd := func() float64 {
		seed = seed*1664525 + 1013904223
		return float64(int32(seed))/2147483648.0 - 0.5
	}

	pcm := make([]byte, n*4)
	for i := 0; i < n; i++ {
		tt := float64(i) / sr
		beat := math.Mod(tt*2, 1)
		env := math.Exp(-beat * 6)

		v := 0.55 * math.Sin(2*math.Pi*55*tt) * (0.4 + 0.6*env) // Bass
		v += 0.22 * math.Sin(2*math.Pi*220*tt)                  // A3
		v += 0.18 * math.Sin(2*math.Pi*277*tt)                  // C#4
		v += 0.16 * math.Sin(2*math.Pi*330*tt)                  // E4
		v += 0.12 * math.Sin(2*math.Pi*880*tt) * (0.5 + 0.5*math.Sin(2*math.Pi*0.7*tt))
		v += 0.10 * math.Sin(2*math.Pi*2600*tt) * math.Exp(-math.Mod(tt*4, 1)*18)
		v += 0.07 * rnd() * math.Exp(-math.Mod(tt*4+0.5, 1)*25) // Hi-Hat
		v *= 0.55

		l := int16(math.Max(-1, math.Min(1, v)) * 26000)
		r := int16(float64(l) * 0.82)
		binary.LittleEndian.PutUint16(pcm[i*4:], uint16(l))
		binary.LittleEndian.PutUint16(pcm[i*4+2:], uint16(r))
	}

	hdr := make([]byte, 44)
	copy(hdr[0:], "RIFF")
	binary.LittleEndian.PutUint32(hdr[4:], uint32(36+len(pcm)))
	copy(hdr[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(hdr[16:], 16)
	binary.LittleEndian.PutUint16(hdr[20:], 1)
	binary.LittleEndian.PutUint16(hdr[22:], 2)
	binary.LittleEndian.PutUint32(hdr[24:], sr)
	binary.LittleEndian.PutUint32(hdr[28:], sr*4)
	binary.LittleEndian.PutUint16(hdr[32:], 4)
	binary.LittleEndian.PutUint16(hdr[34:], 16)
	copy(hdr[36:], "data")
	binary.LittleEndian.PutUint32(hdr[40:], uint32(len(pcm)))

	data = append(data, hdr...)
	data = append(data, pcm...)

	path := filepath.Join(t.TempDir(), "demo.wav")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestPreviewFrames spielt ein Testsignal ab und schreibt für jeden
// Visualizer-Modus einen echten Frame nach /tmp. Nur mit CLIRADIO_PREVIEW=1.
func TestPreviewFrames(t *testing.T) {
	if os.Getenv("CLIRADIO_PREVIEW") == "" {
		t.Skip("nur für die Vorschau")
	}
	t.Setenv("CLIRADIO_CONFIG_DIR", t.TempDir())
	t.Setenv("CLIRADIO_AUDIO_OUT", "null")
	lipgloss.SetColorProfile(termenv.TrueColor)
	colorDepth = colorTrue

	cfg := config.Load()
	p, err := audio.NewPlayer()
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()

	station := core.Track{Kind: core.KindRadio, Name: "SomaFM · Groove Salad", URL: "x1",
		Genre: "downtempo, ambient", Country: "USA", Bitrate: 256}
	cfg.ToggleFavorite(station)
	cfg.ToggleFavorite(core.Track{Kind: core.KindRadio, Name: "FIP", URL: "x2",
		Genre: "eclectic", Country: "Frankreich", Bitrate: 128})
	cfg.AddHistory(core.Track{Kind: core.KindYouTube, Name: "Boards of Canada – Roygbiv", URL: "y1",
		Uploader: "Warp Records", Duration: 152})

	wav := writeWav(t, 30)
	// -re pacet die Datei in Echtzeit; der Null-Sink würde sonst sofort durchlaufen.
	p.Play(audio.Source{Name: "Demo", Feeder: []string{
		"ffmpeg", "-hide_banner", "-loglevel", "error", "-re", "-i", wav, "-f", "wav", "-",
	}})
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) && p.State() != audio.StatePlaying {
		time.Sleep(30 * time.Millisecond)
	}
	if p.State() != audio.StatePlaying {
		t.Fatalf("Wiedergabe startet nicht: %s", p.State())
	}

	for mode := 0; mode < VisModeCount; mode++ {
		m := New(cfg, p, "", "1.2.2")
		m.vis = NewVisualizer(mode)
		mm, _ := m.Update(tea.WindowSizeMsg{Width: 104, Height: 34})
		m = mm.(*Model)
		m.nowPlaying = station
		m.hasNow = true
		m.meta = "Bonobo — Kong (Album Version)"
		m.streamInfo = "MP3 · 44100 Hz · stereo · 256 kbps"
		m.cursor[TabStations] = 3
		m.queue = m.stations

		for f := 0; f < 90; f++ {
			mm, _ = m.Update(tickMsg(time.Now()))
			m = mm.(*Model)
			_ = m.View() // wie im echten Betrieb: jeder Tick rendert
			time.Sleep(12 * time.Millisecond)
		}
		if err := os.WriteFile("/tmp/frame-"+VisModeNames[mode]+".txt", []byte(m.View()), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// Hilfe-Overlay und Suchzeile
	m := New(cfg, p, "", "1.2.2")
	mm, _ := m.Update(tea.WindowSizeMsg{Width: 104, Height: 40})
	m = mm.(*Model)
	m.showHelp = true
	_ = os.WriteFile("/tmp/frame-hilfe.txt", []byte(m.View()), 0o644)

	m2 := New(cfg, p, "", "1.2.2")
	mm2, _ := m2.Update(tea.WindowSizeMsg{Width: 104, Height: 34})
	m2 = mm2.(*Model)
	m2.tab = TabFavorites
	m2.startInput(inputYouTube, "YouTube suchen: ")
	m2.input.SetValue("nils frahm says")
	for f := 0; f < 40; f++ {
		mmx, _ := m2.Update(tickMsg(time.Now()))
		m2 = mmx.(*Model)
		_ = m2.View()
		time.Sleep(12 * time.Millisecond)
	}
	_ = os.WriteFile("/tmp/frame-suche.txt", []byte(m2.View()), 0o644)

	p.Stop()
}
