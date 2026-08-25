package ui

import (
	"strings"

	"github.com/martinbundschuh/cliradio/internal/audio"
)

// Visualizer-Modi
const (
	VisBars = iota
	VisMirror
	VisWave
	VisSpectro
	VisModeCount
)

// VisModeNames sind die Anzeigenamen der Modi.
var VisModeNames = []string{"BALKEN", "SPIEGEL", "WELLE", "SPEKTROGRAMM"}

var blocks = []rune{' ', '▁', '▂', '▃', '▄', '▅', '▆', '▇', '█'}

type cell struct {
	ch  rune
	col RGB
	on  bool
}

// Visualizer rendert das Spektrum als farbige Terminalgrafik.
type Visualizer struct {
	Mode  int
	phase float64
	hist  [][]float64 // Spektrogramm-Verlauf (neueste Spalte zuletzt)
}

// NewVisualizer erzeugt einen Visualizer.
func NewVisualizer(mode int) *Visualizer {
	if mode < 0 || mode >= VisModeCount {
		mode = 0
	}
	return &Visualizer{Mode: mode}
}

// NextMode schaltet auf den nächsten Modus um.
func (v *Visualizer) NextMode() int {
	v.Mode = (v.Mode + 1) % VisModeCount
	v.hist = nil
	return v.Mode
}

// Tick treibt die Animationsphase voran.
func (v *Visualizer) Tick() { v.phase += 0.035 }

// Render zeichnet den aktuellen Modus in ein w×h Zeichenfeld.
func (v *Visualizer) Render(an *audio.Analyzer, w, h int, active bool) string {
	if w < 8 || h < 3 {
		return ""
	}
	grid := newGrid(w, h)

	switch v.Mode {
	case VisMirror:
		v.renderMirror(grid, an, w, h, active)
	case VisWave:
		v.renderWave(grid, an, w, h, active)
	case VisSpectro:
		v.renderSpectro(grid, an, w, h, active)
	default:
		v.renderBars(grid, an, w, h, active)
	}
	return gridString(grid, w, h)
}

func newGrid(w, h int) [][]cell {
	g := make([][]cell, h)
	for y := range g {
		g[y] = make([]cell, w)
		for x := range g[y] {
			g[y][x] = cell{ch: ' '}
		}
	}
	return g
}

// gridString serialisiert das Feld mit möglichst wenigen Farbwechseln.
func gridString(g [][]cell, w, h int) string {
	var b strings.Builder
	b.Grow(w * h * 6)
	for y := 0; y < h; y++ {
		last := RGB{}
		hasColor := false
		trail := 0
		for x := 0; x < w; x++ {
			c := g[y][x]
			if !c.on || c.ch == ' ' {
				if hasColor {
					b.WriteString(ansiReset)
					hasColor = false
				}
				trail++
				continue
			}
			if trail > 0 {
				b.WriteString(strings.Repeat(" ", trail))
				trail = 0
			}
			if !hasColor || c.col != last {
				b.WriteString(c.col.FG())
				last = c.col
				hasColor = true
			}
			b.WriteRune(c.ch)
		}
		if hasColor {
			b.WriteString(ansiReset)
		}
		if y < h-1 {
			b.WriteByte('\n')
		}
	}
	return b.String()
}

// ------------------------------------------------------------------- Balken

func (v *Visualizer) renderBars(g [][]cell, an *audio.Analyzer, w, h int, active bool) {
	barW, gap := 2, 1
	n := (w + gap) / (barW + gap)
	if n < 4 {
		barW, gap = 1, 0
		n = w
	}
	bands, peaks := an.Spectrum(n)
	if bands == nil {
		return
	}
	offset := (w - (n*(barW+gap) - gap)) / 2
	if offset < 0 {
		offset = 0
	}

	for i := 0; i < n; i++ {
		val := bands[i]
		if !active {
			val = idleWave(v.phase, i, n) * 0.35
		}
		level := val * float64(h)
		peakRow := int(peaks[i] * float64(h))
		if !active {
			peakRow = -1
		}
		hue := float64(i)/float64(n)*310 + v.phase*45

		for row := 0; row < h; row++ {
			rel := level - float64(row)
			y := h - 1 - row
			var ch rune
			switch {
			case rel >= 1:
				ch = '█'
			case rel > 0.08:
				ch = blocks[int(rel*8)+1]
			default:
				ch = ' '
			}
			if ch == ' ' {
				continue
			}
			bright := 0.55 + 0.45*float64(row)/float64(h)
			col := HSV(hue+float64(row)*3.2, 0.9, bright)
			for k := 0; k < barW; k++ {
				x := offset + i*(barW+gap) + k
				if x >= 0 && x < w {
					g[y][x] = cell{ch: ch, col: col, on: true}
				}
			}
		}

		// Peak-Cap
		if peakRow > 0 && peakRow < h {
			y := h - 1 - peakRow
			col := HSV(hue+40, 0.25, 1)
			for k := 0; k < barW; k++ {
				x := offset + i*(barW+gap) + k
				if x >= 0 && x < w {
					g[y][x] = cell{ch: '▄', col: col, on: true}
				}
			}
		}
	}
}

// ------------------------------------------------------------------ Spiegel

func (v *Visualizer) renderMirror(g [][]cell, an *audio.Analyzer, w, h int, active bool) {
	barW, gap := 1, 1
	n := (w + gap) / (barW + gap)
	if n < 4 {
		return
	}
	bands, _ := an.Spectrum(n)
	if bands == nil {
		return
	}
	half := h / 2
	if half < 1 {
		half = 1
	}
	center := h / 2
	offset := (w - (n*(barW+gap) - gap)) / 2
	if offset < 0 {
		offset = 0
	}

	for i := 0; i < n; i++ {
		val := bands[i]
		if !active {
			val = idleWave(v.phase, i, n) * 0.3
		}
		level := val * float64(half)
		hue := float64(i)/float64(n)*320 + v.phase*55

		for row := 0; row < half; row++ {
			rel := level - float64(row)
			var chUp, chDn rune
			switch {
			case rel >= 1:
				chUp, chDn = '█', '█'
			case rel > 0.08:
				chUp = blocks[int(rel*8)+1]
				chDn = mirrorBlock(int(rel * 8))
			default:
				continue
			}
			bright := 0.5 + 0.5*float64(row)/float64(half)
			col := HSV(hue, 0.92, bright)
			colDn := HSV(hue+18, 0.7, bright*0.72)

			yUp := center - 1 - row
			yDn := center + row
			for k := 0; k < barW; k++ {
				x := offset + i*(barW+gap) + k
				if x < 0 || x >= w {
					continue
				}
				if yUp >= 0 && yUp < h {
					g[yUp][x] = cell{ch: chUp, col: col, on: true}
				}
				if yDn >= 0 && yDn < h {
					g[yDn][x] = cell{ch: chDn, col: colDn, on: true}
				}
			}
		}
	}
}

var upperBlocks = []rune{' ', '▔', '▔', '▀', '▀', '▀', '█', '█', '█'}

func mirrorBlock(i int) rune {
	if i < 0 {
		i = 0
	}
	if i >= len(upperBlocks) {
		i = len(upperBlocks) - 1
	}
	return upperBlocks[i]
}

// -------------------------------------------------------------------- Welle

func (v *Visualizer) renderWave(g [][]cell, an *audio.Analyzer, w, h int, active bool) {
	wave := an.Waveform(w)
	center := h / 2
	amp := float64(h)/2 - 0.5
	if amp < 1 {
		amp = 1
	}
	prevY := center

	for x := 0; x < w; x++ {
		val := 0.0
		if active && x < len(wave) {
			val = wave[x]
		} else if !active {
			val = idleSine(v.phase, x, w) * 0.4
		}
		y := center - int(val*amp)
		if y < 0 {
			y = 0
		}
		if y >= h {
			y = h - 1
		}

		hue := float64(x)/float64(w)*300 + v.phase*70
		intensity := 0.45 + 0.55*absf(val)

		// Verbindung zum vorherigen Punkt zeichnen
		lo, hi := y, prevY
		if lo > hi {
			lo, hi = hi, lo
		}
		if x == 0 {
			lo, hi = y, y
		}
		for yy := lo; yy <= hi; yy++ {
			if yy < 0 || yy >= h {
				continue
			}
			ch := '│'
			if yy == y {
				ch = '━'
			}
			fade := intensity
			if yy != y {
				fade *= 0.55
			}
			g[yy][x] = cell{ch: ch, col: HSV(hue, 0.9, fade), on: true}
		}
		prevY = y

		// Mittellinie andeuten
		if g[center][x].ch == ' ' && center < h {
			g[center][x] = cell{ch: '·', col: HSV(hue, 0.35, 0.22), on: true}
		}
	}
}

// ------------------------------------------------------------- Spektrogramm

func (v *Visualizer) renderSpectro(g [][]cell, an *audio.Analyzer, w, h int, active bool) {
	bands, _ := an.Spectrum(h)
	if bands == nil {
		return
	}
	col := make([]float64, h)
	for i := range col {
		if active {
			col[i] = bands[i]
		} else {
			col[i] = idleWave(v.phase, i, h) * 0.25
		}
	}
	v.hist = append(v.hist, col)
	if len(v.hist) > w {
		v.hist = v.hist[len(v.hist)-w:]
	}

	start := w - len(v.hist)
	for x := 0; x < len(v.hist); x++ {
		column := v.hist[x]
		for i := 0; i < h && i < len(column); i++ {
			y := h - 1 - i
			m := column[i]
			if m < 0.03 {
				continue
			}
			hue := 250 - m*250 + v.phase*8
			sat := 0.95 - 0.35*m
			val := 0.25 + 0.75*m
			ch := '█'
			if m < 0.18 {
				ch = '░'
			} else if m < 0.38 {
				ch = '▒'
			} else if m < 0.6 {
				ch = '▓'
			}
			xx := start + x
			if xx >= 0 && xx < w {
				g[y][xx] = cell{ch: ch, col: HSV(hue, sat, val), on: true}
			}
		}
	}
}

// ------------------------------------------------------------------ Helfer

// idleWave erzeugt eine ruhige Animation, wenn nichts läuft.
func idleWave(phase float64, i, n int) float64 {
	f := float64(i) / float64(maxi(n, 1))
	return 0.5 + 0.5*sinApprox(phase*1.6+f*6.2)
}

func idleSine(phase float64, x, w int) float64 {
	f := float64(x) / float64(maxi(w, 1))
	return sinApprox(phase*2.2 + f*9.0)
}

func sinApprox(x float64) float64 {
	const twoPi = 6.283185307179586
	x = x - twoPi*float64(int(x/twoPi))
	if x < 0 {
		x += twoPi
	}
	// Bhaskara-Näherung, ausreichend für Animationen
	if x > 3.141592653589793 {
		return -sinApprox(x - 3.141592653589793)
	}
	return 16 * x * (3.141592653589793 - x) / (49.348022005446790 - 4*x*(3.141592653589793-x))
}

func absf(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

func maxi(a, b int) int {
	if a > b {
		return a
	}
	return b
}
