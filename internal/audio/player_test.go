package audio

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// makeTone erzeugt eine kurze WAV-Datei mit einem 1-kHz-Ton.
func makeTone(t *testing.T, seconds int) string {
	t.Helper()
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg nicht verfügbar")
	}
	path := filepath.Join(t.TempDir(), "tone.wav")
	cmd := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-y",
		"-f", "lavfi", "-i", "sine=frequency=1000:sample_rate=44100:duration="+itoa(seconds),
		"-ac", "2", path)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Skipf("Testton konnte nicht erzeugt werden: %v (%s)", err, out)
	}
	return path
}

func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	var b [12]byte
	i := len(b)
	for v > 0 {
		i--
		b[i] = byte('0' + v%10)
		v /= 10
	}
	return string(b[i:])
}

// realtimeSource pact die Datei mit -re in Echtzeit; der Null-Sink würde
// sonst sofort durchlaufen und der Test wäre ein Rennen gegen die Uhr.
func realtimeSource(path string) Source {
	return Source{Name: "Testton", Feeder: []string{
		"ffmpeg", "-hide_banner", "-loglevel", "error", "-re", "-i", path, "-f", "wav", "-",
	}}
}

func newTestPlayer(t *testing.T) *Player {
	t.Helper()
	t.Setenv("CLIRADIO_AUDIO_OUT", "null")
	p, err := NewPlayer()
	if err != nil {
		t.Skipf("Player nicht verfügbar: %v", err)
	}
	if p.Sink() != "null" {
		t.Fatalf("Test-Sink wurde nicht übernommen: %s", p.Sink())
	}
	return p
}

// Der komplette Weg Datei → ffmpeg → Analyzer → Ausgabe muss laufen.
func TestPlayerEndToEnd(t *testing.T) {
	tone := makeTone(t, 20)
	p := newTestPlayer(t)
	defer p.Close()

	p.Play(realtimeSource(tone))

	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) && p.State() != StatePlaying {
		time.Sleep(50 * time.Millisecond)
	}
	if p.State() != StatePlaying {
		t.Fatalf("Player erreicht StatePlaying nicht (Zustand: %s)", p.State())
	}

	time.Sleep(800 * time.Millisecond)

	if el := p.Elapsed(); el < 200*time.Millisecond {
		t.Fatalf("zu wenig abgespielt: %v", el)
	}

	bands, _ := p.Analyzer().Spectrum(32)
	best, bestIdx := 0.0, -1
	for i, v := range bands {
		if v > best {
			best, bestIdx = v, i
		}
	}
	if best < 0.2 {
		t.Fatalf("Analyzer sieht kein Signal (max %.3f)", best)
	}
	// 1 kHz muss in der oberen Hälfte, aber nicht ganz oben liegen
	if bestIdx < 12 || bestIdx > 24 {
		t.Fatalf("1-kHz-Peak an unerwarteter Stelle: Band %d von 32", bestIdx)
	}
	l, r := p.Analyzer().Levels()
	if l < 0.05 || r < 0.05 {
		t.Fatalf("Pegel zu niedrig: %.3f / %.3f", l, r)
	}
}

func TestPlayerPauseAndStop(t *testing.T) {
	tone := makeTone(t, 20)
	p := newTestPlayer(t)
	defer p.Close()

	p.Play(realtimeSource(tone))
	waitState(t, p, StatePlaying, 15*time.Second)

	if !p.TogglePause() {
		t.Fatal("TogglePause hätte pausieren müssen")
	}
	if p.State() != StatePaused {
		t.Fatalf("Zustand ist %s statt PAUSED", p.State())
	}
	time.Sleep(300 * time.Millisecond)
	before := p.Elapsed()
	time.Sleep(500 * time.Millisecond)
	if after := p.Elapsed(); after != before {
		t.Fatalf("Wiedergabe läuft trotz Pause weiter: %v → %v", before, after)
	}

	p.TogglePause()
	time.Sleep(400 * time.Millisecond)
	if p.Elapsed() <= before {
		t.Fatal("Wiedergabe wurde nicht fortgesetzt")
	}

	p.Stop()
	if p.State() != StateStopped {
		t.Fatalf("Zustand ist %s statt STOPPED", p.State())
	}
	if p.Elapsed() != 0 {
		t.Fatalf("Elapsed wurde nicht zurückgesetzt: %v", p.Elapsed())
	}
}

// Ein nicht abspielbarer Nicht-Live-Stream muss als Fehler enden statt zu hängen.
func TestPlayerReportsErrorForBadSource(t *testing.T) {
	p := newTestPlayer(t)
	defer p.Close()

	bad := filepath.Join(t.TempDir(), "kaputt.mp3")
	if err := os.WriteFile(bad, []byte("das ist kein audio"), 0o644); err != nil {
		t.Fatal(err)
	}
	p.Play(Source{Name: "kaputt", URL: bad, Live: false})

	deadline := time.After(20 * time.Second)
	for {
		select {
		case e := <-p.Events():
			if e.Type == EventError {
				return
			}
		case <-deadline:
			t.Fatalf("kein Fehler gemeldet (Zustand: %s)", p.State())
		}
	}
}

func TestVolumeAndMute(t *testing.T) {
	p := newTestPlayer(t)
	defer p.Close()

	p.SetVolume(0.5)
	if got := p.Volume(); got != 0.5 {
		t.Fatalf("Volume %v", got)
	}
	if got := p.AddVolume(0.25); got != 0.75 {
		t.Fatalf("AddVolume %v", got)
	}
	if got := p.AddVolume(10); got != 1.5 {
		t.Fatalf("Obergrenze nicht eingehalten: %v", got)
	}
	if got := p.AddVolume(-10); got != 0 {
		t.Fatalf("Untergrenze nicht eingehalten: %v", got)
	}
	if !p.ToggleMute() || !p.Muted() {
		t.Fatal("Mute schaltet nicht")
	}
	p.AddVolume(0.1)
	if p.Muted() {
		t.Fatal("Lautstärkeänderung hebt Mute nicht auf")
	}
}

func waitState(t *testing.T, p *Player, want State, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if p.State() == want {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("Zustand %s nicht erreicht (aktuell %s)", want, p.State())
}
