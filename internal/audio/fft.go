package audio

import (
	"math"
	"sync"
)

const (
	// FFTSize ist die Fensterbreite der Analyse (Zweierpotenz).
	FFTSize = 2048
	// SampleRate der Audio-Pipeline.
	SampleRate = 44100
	// minFreq / maxFreq spannen das dargestellte Spektrum auf.
	minFreq = 32.0
	maxFreq = 16000.0
)

// Analyzer nimmt PCM-Samples entgegen und liefert daraus ein geglättetes
// Frequenzspektrum sowie eine Wellenform für das Oszilloskop.
type Analyzer struct {
	mu sync.Mutex

	ring   []float64 // Mono-Ringpuffer
	pos    int
	window []float64

	// Geglättete Zustände (abhängig von der Bandanzahl)
	bands   []float64
	peaks   []float64
	peakVel []float64

	scratchRe []float64
	scratchIm []float64
	mags      []float64

	rmsL, rmsR float64
	silence    int
}

// NewAnalyzer erzeugt einen Analyzer mit Hann-Fenster.
func NewAnalyzer() *Analyzer {
	a := &Analyzer{
		ring:      make([]float64, FFTSize),
		window:    make([]float64, FFTSize),
		scratchRe: make([]float64, FFTSize),
		scratchIm: make([]float64, FFTSize),
		mags:      make([]float64, FFTSize/2),
	}
	for i := range a.window {
		a.window[i] = 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(FFTSize-1))
	}
	return a
}

// Push schiebt interleaved Stereo-Samples (s16) in den Ringpuffer.
func (a *Analyzer) Push(samples []int16) {
	if len(samples) < 2 {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()

	var sumL, sumR float64
	n := 0
	for i := 0; i+1 < len(samples); i += 2 {
		l := float64(samples[i]) / 32768.0
		r := float64(samples[i+1]) / 32768.0
		a.ring[a.pos] = (l + r) * 0.5
		a.pos = (a.pos + 1) % FFTSize
		sumL += l * l
		sumR += r * r
		n++
	}
	if n > 0 {
		rl := math.Sqrt(sumL / float64(n))
		rr := math.Sqrt(sumR / float64(n))
		// leichte Glättung der Kanalpegel
		a.rmsL = a.rmsL*0.6 + rl*0.4
		a.rmsR = a.rmsR*0.6 + rr*0.4
		if rl < 0.0005 && rr < 0.0005 {
			a.silence++
		} else {
			a.silence = 0
		}
	}
}

// Levels liefert die geglätteten RMS-Pegel beider Kanäle (0..1).
func (a *Analyzer) Levels() (float64, float64) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return clamp01(a.rmsL * 3.2), clamp01(a.rmsR * 3.2)
}

// Reset löscht alle Zustände (z. B. beim Senderwechsel).
func (a *Analyzer) Reset() {
	a.mu.Lock()
	defer a.mu.Unlock()
	for i := range a.ring {
		a.ring[i] = 0
	}
	for i := range a.bands {
		a.bands[i] = 0
		a.peaks[i] = 0
		a.peakVel[i] = 0
	}
	a.rmsL, a.rmsR = 0, 0
}

// Waveform liefert n Punkte der aktuellen Wellenform im Bereich -1..1.
func (a *Analyzer) Waveform(n int) []float64 {
	if n <= 0 {
		return nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()

	// Nur das jüngste Stück des Puffers zeigen, sonst wirkt die Kurve unruhig.
	span := n * 12
	if span > FFTSize {
		span = FFTSize
	}
	if span < n {
		span = n
	}
	base := FFTSize - span

	out := make([]float64, n)
	step := float64(span) / float64(n)
	for i := 0; i < n; i++ {
		start := base + int(float64(i)*step)
		end := base + int(float64(i+1)*step)
		if end <= start {
			end = start + 1
		}
		// Mittelwert statt Spitzenwert: glättet die Kurve sichtbar
		var sum float64
		cnt := 0
		for j := start; j < end && j < FFTSize; j++ {
			sum += a.ring[(a.pos+j)%FFTSize]
			cnt++
		}
		if cnt > 0 {
			out[i] = sum / float64(cnt)
		}
	}

	// Ein Glättungsdurchgang über die Spalten – ohne ihn zerfällt die Kurve
	// bei höhenreichem Material in einzelne Striche.
	if n >= 3 {
		prev := out[0]
		for i := 1; i < n-1; i++ {
			cur := out[i]
			out[i] = 0.25*prev + 0.5*cur + 0.25*out[i+1]
			prev = cur
		}
	}
	// Weiche Sättigung statt hartem Clipping – sonst wird aus jedem Bass
	// eine Rechteckkurve.
	for i := range out {
		out[i] = math.Tanh(out[i] * 3.0)
	}
	return out
}

// Spectrum berechnet n logarithmisch verteilte Frequenzbänder (0..1)
// samt Peak-Caps. Beide Slices haben die Länge n.
func (a *Analyzer) Spectrum(n int) (bands []float64, peaks []float64) {
	if n <= 0 {
		return nil, nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()

	if len(a.bands) != n {
		a.bands = make([]float64, n)
		a.peaks = make([]float64, n)
		a.peakVel = make([]float64, n)
	}

	// Fenster anwenden
	for i := 0; i < FFTSize; i++ {
		a.scratchRe[i] = a.ring[(a.pos+i)%FFTSize] * a.window[i]
		a.scratchIm[i] = 0
	}
	fft(a.scratchRe, a.scratchIm)

	// Normierung: Hann-Fenster hat einen kohärenten Gewinn von 0,5, deshalb
	// liefert ein Vollausschlag-Sinus nach der Division genau 1,0.
	const norm = 4.0 / float64(FFTSize)
	half := FFTSize / 2
	for i := 0; i < half; i++ {
		a.mags[i] = math.Hypot(a.scratchRe[i], a.scratchIm[i]) * norm
	}

	binHz := float64(SampleRate) / float64(FFTSize)
	logMin := math.Log10(minFreq)
	logMax := math.Log10(maxFreq)

	for b := 0; b < n; b++ {
		f0 := math.Pow(10, logMin+(logMax-logMin)*float64(b)/float64(n))
		f1 := math.Pow(10, logMin+(logMax-logMin)*float64(b+1)/float64(n))
		i0 := int(f0 / binHz)
		i1 := int(f1 / binHz)
		if i1 <= i0 {
			i1 = i0 + 1
		}
		if i0 < 1 {
			i0 = 1
		}
		if i1 > half {
			i1 = half
		}
		var sum float64
		cnt := 0
		for i := i0; i < i1; i++ {
			sum += a.mags[i] * a.mags[i]
			cnt++
		}
		v := 0.0
		if cnt > 0 {
			rms := math.Sqrt(sum / float64(cnt))
			// dB-Skala: 0 dB = Vollausschlag, dargestellt wird -66 dB … -6 dB
			db := 20 * math.Log10(rms+1e-12)
			v = (db + 66) / 60.0
			// Höhen leicht anheben, damit sie nicht untergehen
			v *= 0.72 + 0.55*float64(b)/float64(n)
			v = clamp01(v)
		}

		// Attack schnell, Decay weich
		if v > a.bands[b] {
			a.bands[b] += (v - a.bands[b]) * 0.62
		} else {
			a.bands[b] += (v - a.bands[b]) * 0.20
		}

		// Peak-Caps mit Schwerkraft
		if a.bands[b] >= a.peaks[b] {
			a.peaks[b] = a.bands[b]
			a.peakVel[b] = 0
		} else {
			a.peakVel[b] += 0.0022
			a.peaks[b] -= a.peakVel[b]
			if a.peaks[b] < a.bands[b] {
				a.peaks[b] = a.bands[b]
				a.peakVel[b] = 0
			}
		}
	}

	bands = make([]float64, n)
	peaks = make([]float64, n)
	copy(bands, a.bands)
	copy(peaks, a.peaks)
	return bands, peaks
}

// fft führt eine In-Place Radix-2 FFT aus. len(re) muss eine Zweierpotenz sein.
func fft(re, im []float64) {
	n := len(re)
	if n <= 1 {
		return
	}

	// Bit-Reversal
	for i, j := 1, 0; i < n; i++ {
		bit := n >> 1
		for ; j&bit != 0; bit >>= 1 {
			j ^= bit
		}
		j |= bit
		if i < j {
			re[i], re[j] = re[j], re[i]
			im[i], im[j] = im[j], im[i]
		}
	}

	for length := 2; length <= n; length <<= 1 {
		ang := -2 * math.Pi / float64(length)
		wr := math.Cos(ang)
		wi := math.Sin(ang)
		for i := 0; i < n; i += length {
			cr, ci := 1.0, 0.0
			for j := 0; j < length/2; j++ {
				ur, ui := re[i+j], im[i+j]
				vr := re[i+j+length/2]*cr - im[i+j+length/2]*ci
				vi := re[i+j+length/2]*ci + im[i+j+length/2]*cr
				re[i+j] = ur + vr
				im[i+j] = ui + vi
				re[i+j+length/2] = ur - vr
				im[i+j+length/2] = ui - vi
				ncr := cr*wr - ci*wi
				ci = cr*wi + ci*wr
				cr = ncr
			}
		}
	}
}

func clamp01(v float64) float64 { return clampN(v, 0, 1) }

func clampN(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
