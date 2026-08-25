package audio

import (
	"math"
	"testing"
)

// pushSine schiebt einen Sinus mit der gegebenen Frequenz in den Analyzer.
func pushSine(a *Analyzer, freq float64, n int, amp float64) {
	buf := make([]int16, n*2)
	for i := 0; i < n; i++ {
		v := amp * math.Sin(2*math.Pi*freq*float64(i)/float64(SampleRate))
		s := int16(v * 30000)
		buf[2*i] = s
		buf[2*i+1] = s
	}
	a.Push(buf)
}

func TestFFTIsInvertibleEnough(t *testing.T) {
	// DC-Signal: alle Energie im Bin 0
	re := make([]float64, 64)
	im := make([]float64, 64)
	for i := range re {
		re[i] = 1
	}
	fft(re, im)
	if math.Abs(re[0]-64) > 1e-9 {
		t.Fatalf("DC-Bin falsch: %v", re[0])
	}
	for i := 1; i < len(re); i++ {
		if math.Hypot(re[i], im[i]) > 1e-9 {
			t.Fatalf("Bin %d sollte leer sein, ist %v", i, math.Hypot(re[i], im[i]))
		}
	}
}

func TestFFTSingleTone(t *testing.T) {
	n := 64
	re := make([]float64, n)
	im := make([]float64, n)
	k := 5.0
	for i := 0; i < n; i++ {
		re[i] = math.Cos(2 * math.Pi * k * float64(i) / float64(n))
	}
	fft(re, im)
	peak, peakIdx := 0.0, 0
	for i := 1; i < n/2; i++ {
		if m := math.Hypot(re[i], im[i]); m > peak {
			peak, peakIdx = m, i
		}
	}
	if peakIdx != int(k) {
		t.Fatalf("Peak bei Bin %d erwartet, gefunden %d", int(k), peakIdx)
	}
}

func TestSpectrumFindsTone(t *testing.T) {
	a := NewAnalyzer()
	const bands = 32
	// Analyzer einschwingen lassen (Attack-Glättung)
	for i := 0; i < 40; i++ {
		pushSine(a, 4000, FFTSize, 0.9)
		a.Spectrum(bands)
	}
	b, peaks := a.Spectrum(bands)
	if len(b) != bands || len(peaks) != bands {
		t.Fatalf("falsche Bandanzahl: %d/%d", len(b), len(peaks))
	}
	best, bestIdx := 0.0, 0
	for i, v := range b {
		if v > best {
			best, bestIdx = v, i
		}
	}
	// 4 kHz liegt logarithmisch zwischen 32 Hz und 16 kHz bei ~78 %
	expected := int(math.Log10(4000/minFreq) / math.Log10(maxFreq/minFreq) * bands)
	if bestIdx < expected-2 || bestIdx > expected+2 {
		t.Fatalf("Peak-Band %d erwartet (±2), gefunden %d (Wert %.3f)", expected, bestIdx, best)
	}
	if best < 0.3 {
		t.Fatalf("Peak zu schwach: %.3f", best)
	}
	for i, p := range peaks {
		if p < b[i]-1e-9 {
			t.Fatalf("Peak-Cap %d unter dem Band: %.3f < %.3f", i, p, b[i])
		}
	}
}

func TestSpectrumSilenceIsQuiet(t *testing.T) {
	a := NewAnalyzer()
	silence := make([]int16, FFTSize*2)
	for i := 0; i < 20; i++ {
		a.Push(silence)
		a.Spectrum(24)
	}
	b, _ := a.Spectrum(24)
	for i, v := range b {
		if v > 0.02 {
			t.Fatalf("Band %d bei Stille zu laut: %.3f", i, v)
		}
	}
	l, r := a.Levels()
	if l > 0.01 || r > 0.01 {
		t.Fatalf("Pegel bei Stille zu hoch: %.3f/%.3f", l, r)
	}
}

func TestBandCountChangeIsSafe(t *testing.T) {
	a := NewAnalyzer()
	pushSine(a, 1000, FFTSize, 0.5)
	for _, n := range []int{4, 17, 64, 3, 128, 1} {
		b, p := a.Spectrum(n)
		if len(b) != n || len(p) != n {
			t.Fatalf("n=%d: %d/%d zurückbekommen", n, len(b), len(p))
		}
	}
}

func TestWaveformRange(t *testing.T) {
	a := NewAnalyzer()
	pushSine(a, 220, FFTSize, 1.0)
	w := a.Waveform(80)
	if len(w) != 80 {
		t.Fatalf("80 Punkte erwartet, %d bekommen", len(w))
	}
	nonZero := 0
	for _, v := range w {
		if v < -1 || v > 1 {
			t.Fatalf("Wert außerhalb -1..1: %v", v)
		}
		if math.Abs(v) > 0.1 {
			nonZero++
		}
	}
	if nonZero < 40 {
		t.Fatalf("Wellenform wirkt leer: %d aktive Punkte", nonZero)
	}
}
