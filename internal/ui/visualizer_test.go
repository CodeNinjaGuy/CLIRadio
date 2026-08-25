package ui

import (
	"math"
	"strings"
	"testing"

	"github.com/martinbundschuh/cliradio/internal/audio"
)

func feed(a *audio.Analyzer, freq float64) {
	buf := make([]int16, audio.FFTSize*2)
	for i := 0; i < audio.FFTSize; i++ {
		v := math.Sin(2*math.Pi*freq*float64(i)/float64(audio.SampleRate)) * 22000
		buf[2*i] = int16(v)
		buf[2*i+1] = int16(v * 0.7)
	}
	a.Push(buf)
}

// Alle Modi müssen in allen plausiblen Größen ohne Panic rendern und
// exakt h Zeilen liefern.
func TestVisualizerRendersAllModes(t *testing.T) {
	an := audio.NewAnalyzer()
	feed(an, 1000)

	sizes := [][2]int{{80, 12}, {40, 6}, {120, 14}, {30, 3}, {200, 20}, {9, 3}}
	for mode := 0; mode < VisModeCount; mode++ {
		v := NewVisualizer(mode)
		for _, s := range sizes {
			w, h := s[0], s[1]
			for f := 0; f < 5; f++ {
				v.Tick()
				for _, active := range []bool{true, false} {
					out := v.Render(an, w, h, active)
					if out == "" {
						t.Fatalf("Modus %d, %dx%d: leere Ausgabe", mode, w, h)
					}
					lines := strings.Split(out, "\n")
					if len(lines) != h {
						t.Fatalf("Modus %d, %dx%d: %d Zeilen statt %d", mode, w, h, len(lines), h)
					}
					for i, ln := range lines {
						if got := visibleWidth(ln); got > w {
							t.Fatalf("Modus %d, %dx%d: Zeile %d ist %d Zeichen breit", mode, w, h, i, got)
						}
					}
				}
			}
		}
	}
}

func TestVisualizerTooSmall(t *testing.T) {
	an := audio.NewAnalyzer()
	v := NewVisualizer(VisBars)
	if out := v.Render(an, 4, 2, true); out != "" {
		t.Fatalf("bei winziger Fläche wird eine leere Ausgabe erwartet")
	}
}

func TestNextModeCycles(t *testing.T) {
	v := NewVisualizer(0)
	seen := map[int]bool{0: true}
	for i := 0; i < VisModeCount-1; i++ {
		seen[v.NextMode()] = true
	}
	if len(seen) != VisModeCount {
		t.Fatalf("nicht alle Modi durchlaufen: %v", seen)
	}
	if v.NextMode() != 0 {
		t.Fatalf("Modus sollte wieder bei 0 beginnen")
	}
}

func TestMarqueeScrolls(t *testing.T) {
	s := "Ein sehr langer Songtitel, der garantiert nicht in die Zeile passt"
	a := marquee(s, 20, 0)
	b := marquee(s, 20, 40)
	if len([]rune(a)) != 20 || len([]rune(b)) != 20 {
		t.Fatalf("Marquee liefert falsche Länge: %d / %d", len([]rune(a)), len([]rune(b)))
	}
	if a == b {
		t.Fatalf("Marquee bewegt sich nicht")
	}
	short := marquee("kurz", 20, 5)
	if short != "kurz" {
		t.Fatalf("kurzer Text darf nicht scrollen: %q", short)
	}
}

func TestTruncateKeepsAnsiSafe(t *testing.T) {
	colored := HSV(200, 1, 1).FG() + "Hallo Welt, das ist lang" + ansiReset
	out := truncate2(colored, 10)
	if visibleWidth(out) > 10 {
		t.Fatalf("truncate2 liefert %d sichtbare Zeichen", visibleWidth(out))
	}
	if !strings.HasSuffix(out, ansiReset) {
		t.Fatalf("Farbe wird nicht zurückgesetzt")
	}
}

// visibleWidth zählt Zeichen ohne ANSI-Sequenzen.
func visibleWidth(s string) int {
	n, inEsc := 0, false
	for _, r := range s {
		switch {
		case r == '\x1b':
			inEsc = true
		case inEsc:
			if r == 'm' {
				inEsc = false
			}
		default:
			n++
		}
	}
	return n
}
