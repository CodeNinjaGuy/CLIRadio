package audio

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// State beschreibt den Zustand der Wiedergabe.
type State int

const (
	StateStopped State = iota
	StateBuffering
	StatePlaying
	StatePaused
	StateError
)

func (s State) String() string {
	switch s {
	case StateBuffering:
		return "BUFFERING"
	case StatePlaying:
		return "PLAYING"
	case StatePaused:
		return "PAUSED"
	case StateError:
		return "ERROR"
	default:
		return "STOPPED"
	}
}

// EventType unterscheidet die Meldungen des Players.
type EventType int

const (
	EventState EventType = iota
	EventMeta            // ICY-StreamTitle
	EventInfo            // Stationsname / Codec-Infos
	EventError
	EventEnded
)

// Event ist eine Meldung des Players an die Oberfläche.
type Event struct {
	Type  EventType
	State State
	Text  string
}

// Source beschreibt, was abgespielt werden soll.
type Source struct {
	Name string
	// URL wird direkt an ffmpeg übergeben (Radio-Streams, lokale Dateien).
	URL string
	// Feeder ist ein alternativer Prozess, der die Mediendaten nach stdout
	// schreibt (z. B. yt-dlp). Hat Vorrang vor URL.
	Feeder []string
	Live   bool
}

var (
	reStreamTitle = regexp.MustCompile(`(?i)Metadata update for StreamTitle:\s*(.+)`)
	reIcyTitle    = regexp.MustCompile(`(?i)StreamTitle\s*[=:]\s*'?([^';]+)`)
	reIcyName     = regexp.MustCompile(`(?i)^\s*(?:icy-name|service_name|StreamName)\s*:\s*(.+)$`)
	reAudioLine   = regexp.MustCompile(`(?i)Stream #\d+:\d+.*?Audio:\s*([^,]+),\s*(\d+)\s*Hz,\s*([^,]+)(?:,[^,]*)?(?:,\s*(\d+)\s*kb/s)?`)
)

// Player dekodiert einen Stream mit ffmpeg, analysiert das PCM und schiebt es
// an ein zweites ffmpeg, das die Soundkarte bedient. Es wird kein cgo benötigt.
type Player struct {
	mu sync.Mutex

	analyzer *Analyzer
	events   chan Event

	volBits atomic.Uint64
	muted   atomic.Bool
	paused  atomic.Bool

	state   State
	current Source
	gen     atomic.Int64

	samples atomic.Int64 // abgespielte Frames
	sink    string
	sinkBin string
	sinkArg []string

	dec    *exec.Cmd
	feeder *exec.Cmd
	out    *exec.Cmd
	outIn  io.WriteCloser

	recording atomic.Bool
	recOut    *exec.Cmd
	recIn     io.WriteCloser
	recPath   string

	stopOnce chan struct{}
}

// NewPlayer legt einen Player an. ffmpeg muss im PATH liegen.
func NewPlayer() (*Player, error) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		return nil, errors.New("ffmpeg wurde nicht gefunden – bitte installieren (macOS: brew install ffmpeg)")
	}
	p := &Player{
		analyzer: NewAnalyzer(),
		events:   make(chan Event, 128),
		state:    StateStopped,
	}
	p.SetVolume(0.8)
	p.sink, p.sinkBin, p.sinkArg = detectSink()
	if p.sink == "" {
		return nil, errors.New("kein Audio-Ausgabegerät gefunden (audiotoolbox/pulse/alsa/ffplay)")
	}
	return p, nil
}

// Analyzer gibt den Spektrum-Analyzer zurück.
func (p *Player) Analyzer() *Analyzer { return p.analyzer }

// Events liefert den Meldungskanal.
func (p *Player) Events() <-chan Event { return p.events }

// Sink meldet das verwendete ffmpeg-Ausgabegerät.
func (p *Player) Sink() string { return p.sink }

// SetSink erzwingt ein bestimmtes Ausgabegerät.
func (p *Player) SetSink(name string) {
	if name == "" {
		return
	}
	if spec, ok := sinks[name]; ok {
		p.mu.Lock()
		p.sink, p.sinkBin, p.sinkArg = name, spec.bin, spec.args
		p.mu.Unlock()
	}
}

// IsRecording meldet, ob das laufende Audio gerade zusätzlich mitgeschnitten wird.
func (p *Player) IsRecording() bool { return p.recording.Load() }

// RecordingPath liefert den Zielpfad der laufenden Aufnahme (leer, wenn keine läuft).
func (p *Player) RecordingPath() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.recPath
}

// StartRecording schneidet das gerade abgespielte Audio zusätzlich als MP3
// mit. Läuft unabhängig vom Decoder/Ausgabe-Prozess weiter, auch über
// Livestream-Reconnects hinweg.
func (p *Player) StartRecording(path string) error {
	if p.State() == StateStopped {
		return errors.New("es läuft gerade nichts, das aufgenommen werden könnte")
	}
	if p.recording.Load() {
		return errors.New("es läuft bereits eine Aufnahme")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}

	cmd := exec.Command("ffmpeg",
		"-hide_banner", "-nostdin", "-loglevel", "error",
		"-f", "s16le", "-ar", fmt.Sprint(SampleRate), "-ac", "2", "-i", "pipe:0",
		"-codec:a", "libmp3lame", "-qscale:a", "2",
		"-y", path,
	)
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		_ = in.Close()
		return fmt.Errorf("Aufnahme-Encoder konnte nicht gestartet werden: %w", err)
	}

	p.mu.Lock()
	p.recOut, p.recIn, p.recPath = cmd, in, path
	p.mu.Unlock()
	p.recording.Store(true)
	return nil
}

// StopRecording beendet eine laufende Aufnahme und gibt deren Dateipfad
// zurück (leer, wenn keine Aufnahme lief).
func (p *Player) StopRecording() string {
	if !p.recording.Load() {
		return ""
	}
	p.recording.Store(false)

	p.mu.Lock()
	cmd, in, path := p.recOut, p.recIn, p.recPath
	p.recOut, p.recIn, p.recPath = nil, nil, ""
	p.mu.Unlock()

	if in != nil {
		_ = in.Close()
	}
	if cmd != nil {
		_ = cmd.Wait()
	}
	return path
}

// Volume liefert die Lautstärke (0..1.5).
func (p *Player) Volume() float64 {
	return math.Float64frombits(p.volBits.Load())
}

// SetVolume setzt die Lautstärke.
func (p *Player) SetVolume(v float64) {
	p.volBits.Store(math.Float64bits(clampN(v, 0, 1.5)))
}

// AddVolume verändert die Lautstärke relativ und liefert den neuen Wert.
func (p *Player) AddVolume(d float64) float64 {
	v := clampN(p.Volume()+d, 0, 1.5)
	p.SetVolume(v)
	if v > 0 {
		p.muted.Store(false)
	}
	return v
}

// ToggleMute schaltet stumm.
func (p *Player) ToggleMute() bool {
	m := !p.muted.Load()
	p.muted.Store(m)
	return m
}

// Muted meldet den Stummschaltzustand.
func (p *Player) Muted() bool { return p.muted.Load() }

// State liefert den aktuellen Zustand.
func (p *Player) State() State {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.state
}

// Current liefert die laufende Quelle.
func (p *Player) Current() Source {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.current
}

// Elapsed liefert die bisher abgespielte Zeit.
func (p *Player) Elapsed() time.Duration {
	return time.Duration(p.samples.Load()) * time.Second / time.Duration(SampleRate)
}

// TogglePause pausiert bzw. setzt fort. Die Pause wirkt über den Rückstau der
// Pipe, d. h. auch ffmpeg hält an.
func (p *Player) TogglePause() bool {
	if p.State() == StateStopped {
		return false
	}
	pv := !p.paused.Load()
	p.paused.Store(pv)
	p.mu.Lock()
	if pv {
		p.state = StatePaused
	} else if p.state == StatePaused {
		p.state = StatePlaying
	}
	st := p.state
	p.mu.Unlock()
	p.emit(Event{Type: EventState, State: st})
	return pv
}

// Stop beendet die Wiedergabe.
func (p *Player) Stop() {
	p.gen.Add(1)
	if path := p.StopRecording(); path != "" {
		p.emit(Event{Type: EventInfo, Text: "Aufnahme gespeichert: " + path})
	}
	p.killProcs()
	p.paused.Store(false)
	p.analyzer.Reset()
	p.mu.Lock()
	p.state = StateStopped
	p.current = Source{}
	p.mu.Unlock()
	p.samples.Store(0)
	p.emit(Event{Type: EventState, State: StateStopped})
}

// Play startet eine neue Quelle. Ein laufender Stream wird zuvor beendet.
func (p *Player) Play(src Source) {
	p.gen.Add(1)
	gen := p.gen.Load()

	if path := p.StopRecording(); path != "" {
		p.emit(Event{Type: EventInfo, Text: "Aufnahme gespeichert: " + path})
	}
	p.killProcs()
	p.paused.Store(false)
	p.analyzer.Reset()
	p.samples.Store(0)

	p.mu.Lock()
	p.current = src
	p.state = StateBuffering
	p.mu.Unlock()
	p.emit(Event{Type: EventState, State: StateBuffering})

	go p.run(gen, src)
}

func (p *Player) run(gen int64, src Source) {
	attempt := 0
	for {
		if p.gen.Load() != gen {
			return
		}
		err := p.stream(gen, src)
		if p.gen.Load() != gen {
			return
		}
		if err == nil {
			// Regulär zu Ende (z. B. YouTube-Video fertig)
			p.mu.Lock()
			p.state = StateStopped
			p.mu.Unlock()
			p.emit(Event{Type: EventEnded})
			return
		}
		attempt++
		if !src.Live || attempt > 6 {
			p.mu.Lock()
			p.state = StateError
			p.mu.Unlock()
			p.emit(Event{Type: EventError, Text: err.Error()})
			return
		}
		p.emit(Event{Type: EventInfo, Text: fmt.Sprintf("Verbindung verloren – neuer Versuch %d/6 …", attempt)})
		p.mu.Lock()
		p.state = StateBuffering
		p.mu.Unlock()
		select {
		case <-time.After(time.Duration(attempt) * time.Second):
		}
	}
}

// stream baut die Prozesskette auf und pumpt PCM, bis der Stream endet.
func (p *Player) stream(gen int64, src Source) error {
	decArgs := []string{
		"-hide_banner", "-nostdin", "-loglevel", "info",
	}
	var feeder *exec.Cmd

	if len(src.Feeder) > 0 {
		feeder = exec.Command(src.Feeder[0], src.Feeder[1:]...)
		feeder.Stderr = io.Discard
		decArgs = append(decArgs, "-i", "pipe:0")
	} else {
		// Reconnect-/HTTP-Optionen gibt es nur beim http(s)-Protokoll –
		// bei lokalen Dateien bricht ffmpeg damit ab.
		if isHTTP(src.URL) {
			decArgs = append(decArgs,
				"-reconnect", "1",
				"-reconnect_streamed", "1",
				"-reconnect_delay_max", "5",
				"-rw_timeout", "15000000",
				"-user_agent", "CLIRadio/1.0",
			)
		}
		decArgs = append(decArgs, "-i", src.URL)
	}
	decArgs = append(decArgs,
		"-vn", "-sn", "-dn",
		"-f", "s16le", "-acodec", "pcm_s16le",
		"-ar", fmt.Sprint(SampleRate), "-ac", "2",
		"-",
	)

	dec := exec.Command("ffmpeg", decArgs...)
	decOut, err := dec.StdoutPipe()
	if err != nil {
		return err
	}
	decErr, err := dec.StderrPipe()
	if err != nil {
		return err
	}
	if feeder != nil {
		fp, err := feeder.StdoutPipe()
		if err != nil {
			return err
		}
		dec.Stdin = fp
	}

	p.mu.Lock()
	sinkBin := p.sinkBin
	if sinkBin == "" {
		sinkBin = "ffmpeg"
	}
	common := []string{"-hide_banner", "-nostdin", "-loglevel", "error"}
	var outArgs []string
	if sinkBin == "ffplay" {
		// ffplay spielt PCM direkt über SDL2 ab (Windows: WASAPI/DirectSound
		// unter der Haube) – ffmpeg selbst hat dort kein Audio-Ausgabegerät.
		outArgs = append(append([]string{}, common...),
			"-autoexit", "-nodisp",
			"-f", "s16le", "-ar", fmt.Sprint(SampleRate), "-ac", "2", "-i", "pipe:0")
	} else {
		outArgs = append(append([]string{}, common...),
			"-f", "s16le", "-ar", fmt.Sprint(SampleRate), "-ac", "2", "-i", "pipe:0")
		outArgs = append(outArgs, p.sinkArg...)
	}
	p.mu.Unlock()

	out := exec.Command(sinkBin, outArgs...)
	outIn, err := out.StdinPipe()
	if err != nil {
		return err
	}
	out.Stderr = io.Discard

	if err := out.Start(); err != nil {
		return fmt.Errorf("Audioausgabe konnte nicht gestartet werden: %w", err)
	}
	if feeder != nil {
		if err := feeder.Start(); err != nil {
			_ = outIn.Close()
			_ = out.Process.Kill()
			return fmt.Errorf("%s konnte nicht gestartet werden: %w", src.Feeder[0], err)
		}
	}
	if err := dec.Start(); err != nil {
		_ = outIn.Close()
		_ = out.Process.Kill()
		if feeder != nil {
			_ = feeder.Process.Kill()
		}
		return fmt.Errorf("Decoder konnte nicht gestartet werden: %w", err)
	}

	p.mu.Lock()
	p.dec, p.out, p.outIn, p.feeder = dec, out, outIn, feeder
	p.mu.Unlock()

	go p.scanMeta(gen, decErr)

	pumpErr := p.pump(gen, decOut, outIn)

	_ = outIn.Close()
	_ = dec.Wait()
	if feeder != nil {
		_ = feeder.Process.Kill()
		_ = feeder.Wait()
	}
	_ = out.Wait()

	return pumpErr
}

// pump liest PCM, analysiert es und reicht es an die Ausgabe weiter.
func (p *Player) pump(gen int64, r io.Reader, w io.Writer) error {
	const chunk = 4096 // 1024 Frames
	buf := make([]byte, chunk)
	pcm := make([]int16, chunk/2)
	br := bufio.NewReaderSize(r, 1<<16)
	started := false
	var lastErr error

	for {
		if p.gen.Load() != gen {
			return nil
		}
		if p.paused.Load() {
			time.Sleep(60 * time.Millisecond)
			continue
		}

		n, err := io.ReadFull(br, buf)
		if n > 0 {
			frames := n / 4
			cnt := n / 2
			for i := 0; i < cnt; i++ {
				pcm[i] = int16(uint16(buf[2*i]) | uint16(buf[2*i+1])<<8)
			}
			p.analyzer.Push(pcm[:cnt])

			if p.recording.Load() {
				p.mu.Lock()
				recIn := p.recIn
				p.mu.Unlock()
				if recIn != nil {
					_, _ = recIn.Write(buf[:n])
				}
			}

			gain := p.Volume()
			if p.muted.Load() {
				gain = 0
			}
			if gain != 1.0 {
				for i := 0; i < cnt; i++ {
					v := float64(pcm[i]) * gain
					if v > 32767 {
						v = 32767
					} else if v < -32768 {
						v = -32768
					}
					s := int16(v)
					buf[2*i] = byte(uint16(s))
					buf[2*i+1] = byte(uint16(s) >> 8)
				}
			}
			if _, werr := w.Write(buf[:n]); werr != nil {
				return nil // Ausgabe geschlossen (Stop)
			}
			p.samples.Add(int64(frames))

			if !started {
				started = true
				p.mu.Lock()
				if p.state == StateBuffering {
					p.state = StatePlaying
				}
				st := p.state
				p.mu.Unlock()
				p.emit(Event{Type: EventState, State: st})
			}
		}
		if err != nil {
			if err == io.EOF || err == io.ErrUnexpectedEOF {
				if started {
					return nil
				}
				lastErr = errors.New("Stream lieferte keine Audiodaten")
			} else {
				lastErr = err
			}
			return lastErr
		}
	}
}

// scanMeta liest ffmpeg-stderr und filtert ICY-Metadaten heraus.
func (p *Player) scanMeta(gen int64, r io.Reader) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 512*1024)
	lastTitle := ""

	for sc.Scan() {
		line := sc.Text()
		if p.gen.Load() != gen {
			return
		}
		switch {
		case reStreamTitle.MatchString(line):
			m := reStreamTitle.FindStringSubmatch(line)
			t := cleanMeta(m[1])
			if t != "" && t != lastTitle {
				lastTitle = t
				p.emit(Event{Type: EventMeta, Text: t})
			}
		case strings.Contains(line, "StreamTitle") && reIcyTitle.MatchString(line):
			m := reIcyTitle.FindStringSubmatch(line)
			t := cleanMeta(m[1])
			if t != "" && t != lastTitle {
				lastTitle = t
				p.emit(Event{Type: EventMeta, Text: t})
			}
		case reIcyName.MatchString(line):
			m := reIcyName.FindStringSubmatch(line)
			if n := cleanMeta(m[1]); n != "" {
				p.emit(Event{Type: EventInfo, Text: "Station: " + n})
			}
		case reAudioLine.MatchString(line):
			m := reAudioLine.FindStringSubmatch(line)
			codec := strings.TrimSpace(m[1])
			info := strings.ToUpper(codec) + " · " + m[2] + " Hz · " + strings.TrimSpace(m[3])
			if m[4] != "" {
				info += " · " + m[4] + " kbps"
			}
			p.emit(Event{Type: EventInfo, Text: info})
		}
	}
}

func (p *Player) emit(e Event) {
	select {
	case p.events <- e:
	default:
	}
}

func (p *Player) killProcs() {
	p.mu.Lock()
	dec, out, outIn, feeder := p.dec, p.out, p.outIn, p.feeder
	p.dec, p.out, p.outIn, p.feeder = nil, nil, nil, nil
	p.mu.Unlock()

	if outIn != nil {
		_ = outIn.Close()
	}
	for _, c := range []*exec.Cmd{dec, feeder, out} {
		if c != nil && c.Process != nil {
			_ = c.Process.Kill()
		}
	}
}

// Close räumt alle Prozesse ab.
func (p *Player) Close() {
	p.gen.Add(1)
	p.StopRecording()
	p.killProcs()
}

// ---------------------------------------------------------------- Ausgabegerät

// sinkSpec beschreibt, welches Programm die Soundkarte bedient. Für alle
// Unix-Sinks ist das ein zweiter ffmpeg-Prozess mit einem Ausgabegerät
// (-f <device>). Windows hat dort kein nutzbares ffmpeg-Ausgabegerät (das
// "sdl"-Device von ffmpeg gibt nur Video aus), deshalb übernimmt dort
// stattdessen ffplay die Wiedergabe – das bringt jede ffmpeg-Windows-
// Distribution mit und spielt PCM direkt über SDL2 (WASAPI/DirectSound) ab.
type sinkSpec struct {
	bin  string
	args []string
}

var sinks = map[string]sinkSpec{
	"audiotoolbox": {"ffmpeg", []string{"-f", "audiotoolbox", "-"}},
	"pulse":        {"ffmpeg", []string{"-f", "pulse", "CLIRadio"}},
	"alsa":         {"ffmpeg", []string{"-f", "alsa", "default"}},
	"sdl":          {"ffmpeg", []string{"-f", "sdl", "CLIRadio"}},
	"sdl,sdl2":     {"ffmpeg", []string{"-f", "sdl", "CLIRadio"}},
	"oss":          {"ffmpeg", []string{"-f", "oss", "/dev/dsp"}},
	// "null" verwirft die Ausgabe – nützlich für Tests und headless-Betrieb.
	"null": {"ffmpeg", []string{"-f", "null", "-"}},
	// ffplay braucht kein Ausgabegerät – args werden beim Prozessaufbau ergänzt.
	"ffplay": {"ffplay", nil},
}

func sinkPreference() []string {
	switch runtime.GOOS {
	case "darwin":
		return []string{"audiotoolbox", "sdl,sdl2", "sdl"}
	case "windows":
		return []string{"ffplay", "sdl,sdl2", "sdl"}
	default:
		return []string{"pulse", "alsa", "sdl,sdl2", "sdl", "oss"}
	}
}

// detectSink fragt ffmpeg nach verfügbaren Ausgabegeräten und prüft für
// ffplay separat, ob es im PATH liegt (ffmpeg -devices listet es nicht,
// da es kein ffmpeg-Ausgabegerät, sondern ein eigenes Programm ist).
func detectSink() (name, bin string, args []string) {
	hasFfplay := false
	if _, err := exec.LookPath("ffplay"); err == nil {
		hasFfplay = true
	}

	if forced := os.Getenv("CLIRADIO_AUDIO_OUT"); forced != "" {
		if spec, ok := sinks[forced]; ok && (spec.bin != "ffplay" || hasFfplay) {
			return forced, spec.bin, spec.args
		}
	}

	available := map[string]bool{}
	cmd := exec.Command("ffmpeg", "-hide_banner", "-devices")
	outBytes, _ := cmd.CombinedOutput()
	for _, line := range strings.Split(string(outBytes), "\n") {
		if len(line) < 4 {
			continue
		}
		flags := line[:3]
		if !strings.Contains(flags, "E") {
			continue
		}
		fields := strings.Fields(line[3:])
		if len(fields) > 0 {
			available[fields[0]] = true
		}
	}

	pick := func() (string, sinkSpec, bool) {
		for _, n := range sinkPreference() {
			spec, ok := sinks[n]
			if !ok {
				continue
			}
			if spec.bin == "ffplay" {
				if hasFfplay {
					return n, spec, true
				}
				continue
			}
			if available[n] {
				return n, spec, true
			}
		}
		return "", sinkSpec{}, false
	}
	if n, spec, ok := pick(); ok {
		return n, spec.bin, spec.args
	}

	// Fallback: Standard des Betriebssystems annehmen, auch ohne Bestätigung
	// durch "ffmpeg -devices".
	for _, n := range sinkPreference() {
		if spec, ok := sinks[n]; ok {
			if spec.bin == "ffplay" && !hasFfplay {
				continue
			}
			return n, spec.bin, spec.args
		}
	}
	return "", "", nil
}

func isHTTP(u string) bool {
	l := strings.ToLower(u)
	return strings.HasPrefix(l, "http://") || strings.HasPrefix(l, "https://")
}

func cleanMeta(s string) string {
	s = strings.TrimSpace(s)
	s = strings.Trim(s, "';\"")
	s = strings.TrimSpace(s)
	if strings.EqualFold(s, "unknown") || s == "-" {
		return ""
	}
	return s
}
