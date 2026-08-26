package ui

import (
	"context"
	"fmt"
	"math/rand"
	"path/filepath"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/martinbundschuh/cliradio/internal/audio"
	"github.com/martinbundschuh/cliradio/internal/config"
	"github.com/martinbundschuh/cliradio/internal/core"
	"github.com/martinbundschuh/cliradio/internal/sources"
)

// Tabs
const (
	TabStations = iota
	TabFavorites
	TabHistory
	TabResults
	tabCount
)

var tabNames = [tabCount]string{"SENDER", "FAVORITEN", "VERLAUF", "SUCHE"}

// Eingabemodi
const (
	inputNone = iota
	inputRadio
	inputYouTube
	inputURL
)

// videoQuality ist eine wählbare Zielqualität für den YouTube-Video-Download.
type videoQuality struct{ Label, Format string }

var videoQualities = []videoQuality{
	{"Beste verfügbare Qualität", videoFormat(0)},
	{"1080p", videoFormat(1080)},
	{"720p", videoFormat(720)},
	{"480p", videoFormat(480)},
	{"360p", videoFormat(360)},
}

// videoFormat baut eine yt-dlp-Formatauswahl, die H.264/AAC erzwingt (mit
// Fallback auf alles andere). Ohne das landet oft VP9/AV1 im MP4-Container,
// das QuickTime & Co. zwar öffnen, aber ohne Bild abspielen.
func videoFormat(maxHeight int) string {
	h := ""
	if maxHeight > 0 {
		h = fmt.Sprintf("[height<=%d]", maxHeight)
	}
	return fmt.Sprintf(
		"bestvideo[vcodec^=avc1]%s+bestaudio[ext=m4a]/best[vcodec^=avc1]%s/bestvideo%s+bestaudio/best%s",
		h, h, h, h,
	)
}

type tickMsg time.Time
type eventMsg audio.Event
type searchMsg struct {
	title  string
	tracks []core.Track
	err    error
	focus  bool
}
type statusMsg struct {
	text string
	err  bool
}

// Model ist das Bubble-Tea-Modell der Anwendung.
type Model struct {
	cfg     *config.Config
	player  *audio.Player
	vis     *Visualizer
	version string

	width, height int
	ready         bool

	tab    int
	cursor [tabCount]int
	offset [tabCount]int

	stations     []core.Track
	results      []core.Track
	resultsTitle string

	input     textinput.Model
	inputMode int

	nowPlaying  core.Track
	hasNow      bool
	queue       []core.Track
	queueIdx    int
	meta        string
	streamInfo  string
	statusText  string
	statusErr   bool
	statusUntil time.Time

	loading     bool
	loadingText string
	frame       int
	showHelp    bool
	marquee     int
	quitting    bool
	autoplay    string
	lastState   audio.State

	qualityPicking bool
	qualityTrack   core.Track
	qualityCursor  int

	// ctx wird beim Beenden abgebrochen. Bubble Tea wartet beim Herunter-
	// fahren auf alle laufenden Commands – ohne das würden der Event-
	// Listener und laufende Suchen das Programm blockieren.
	ctx    context.Context
	cancel context.CancelFunc
}

// New erzeugt das Modell.
func New(cfg *config.Config, p *audio.Player, autoplay, version string) *Model {
	ti := textinput.New()
	ti.Prompt = ""
	ti.CharLimit = 120
	ti.Placeholder = "Suchbegriff …"

	p.SetVolume(cfg.Volume)
	if cfg.AudioOut != "" {
		p.SetSink(cfg.AudioOut)
	}

	ctx, cancel := context.WithCancel(context.Background())
	m := &Model{
		ctx:      ctx,
		cancel:   cancel,
		cfg:      cfg,
		player:   p,
		vis:      NewVisualizer(cfg.VisMode),
		stations: sources.DefaultStations(),
		input:    ti,
		autoplay: autoplay,
		version:  version,
	}
	return m
}

// Init startet Timer und Event-Abo.
func (m *Model) Init() tea.Cmd {
	cmds := []tea.Cmd{tickCmd(), m.listenPlayer()}
	if m.autoplay != "" {
		cmds = append(cmds, m.handleOpen(m.autoplay))
	}
	return tea.Batch(cmds...)
}

func tickCmd() tea.Cmd {
	return tea.Tick(45*time.Millisecond, func(t time.Time) tea.Msg { return tickMsg(t) })
}

func (m *Model) listenPlayer() tea.Cmd {
	return func() tea.Msg {
		select {
		case e, ok := <-m.player.Events():
			if !ok {
				return nil
			}
			return eventMsg(e)
		case <-m.ctx.Done():
			return nil
		}
	}
}

// ------------------------------------------------------------------- Update

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {

	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.ready = true
		return m, nil

	case tickMsg:
		m.frame++
		m.vis.Tick()
		m.marquee++
		if !m.statusUntil.IsZero() && time.Now().After(m.statusUntil) {
			m.statusText = ""
			m.statusErr = false
			m.statusUntil = time.Time{}
		}
		return m, tickCmd()

	case eventMsg:
		return m, tea.Batch(m.handleEvent(audio.Event(msg)), m.listenPlayer())

	case searchMsg:
		m.loading = false
		if msg.err != nil {
			m.setStatus(msg.err.Error(), true)
			return m, nil
		}
		m.results = msg.tracks
		m.resultsTitle = msg.title
		m.tab = TabResults
		m.cursor[TabResults] = 0
		m.offset[TabResults] = 0
		if len(msg.tracks) == 0 {
			m.setStatus("Keine Treffer für "+msg.title, true)
		} else {
			m.setStatus(fmt.Sprintf("%d Treffer · %s", len(msg.tracks), msg.title), false)
		}
		if msg.focus && len(msg.tracks) > 0 {
			return m, m.playIndex(msg.tracks, 0)
		}
		return m, nil

	case statusMsg:
		m.loading = false
		m.setStatus(msg.text, msg.err)
		return m, nil

	case tea.KeyMsg:
		return m.handleKey(msg)
	}

	return m, nil
}

func (m *Model) handleEvent(e audio.Event) tea.Cmd {
	switch e.Type {
	case audio.EventMeta:
		m.meta = e.Text
		m.marquee = 0
	case audio.EventInfo:
		if strings.HasPrefix(e.Text, "Station: ") {
			if m.meta == "" {
				m.meta = strings.TrimPrefix(e.Text, "Station: ")
			}
		} else if strings.Contains(e.Text, "Hz") {
			m.streamInfo = e.Text
		} else {
			m.setStatus(e.Text, false)
		}
	case audio.EventError:
		m.setStatus(e.Text, true)
	case audio.EventState:
		m.lastState = e.State
	case audio.EventEnded:
		// nächsten Titel der Warteschlange starten
		if m.queueIdx+1 < len(m.queue) {
			return m.playIndex(m.queue, m.queueIdx+1)
		}
		m.hasNow = false
		m.meta = ""
		m.setStatus("Wiedergabe beendet", false)
	}
	return nil
}

func (m *Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	// Eingabezeile aktiv
	if m.inputMode != inputNone {
		switch msg.Type {
		case tea.KeyEsc:
			m.inputMode = inputNone
			m.input.Blur()
			m.input.SetValue("")
			return m, nil
		case tea.KeyEnter:
			q := strings.TrimSpace(m.input.Value())
			mode := m.inputMode
			m.inputMode = inputNone
			m.input.Blur()
			m.input.SetValue("")
			if q == "" {
				return m, nil
			}
			switch mode {
			case inputRadio:
				m.loading = true
				m.loadingText = "suche"
				return m, m.searchRadio(q)
			case inputYouTube:
				m.loading = true
				m.loadingText = "suche"
				return m, m.searchYouTube(q)
			case inputURL:
				// handleOpen entscheidet selbst, ob gesucht oder gespielt wird
				return m, m.handleOpen(q)
			}
			return m, nil
		}
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		return m, cmd
	}

	if m.showHelp {
		switch msg.String() {
		case "?", "esc", "q", "enter", " ":
			m.showHelp = false
			return m, nil
		}
		return m, nil
	}

	if m.qualityPicking {
		switch msg.String() {
		case "esc", "q":
			m.qualityPicking = false
		case "up", "k":
			if m.qualityCursor > 0 {
				m.qualityCursor--
			}
		case "down", "j":
			if m.qualityCursor < len(videoQualities)-1 {
				m.qualityCursor++
			}
		case "enter":
			q := videoQualities[m.qualityCursor]
			t := m.qualityTrack
			m.qualityPicking = false
			m.loading = true
			m.loadingText = "lade Video (" + q.Label + ")"
			return m, m.downloadVideo(t, q)
		}
		return m, nil
	}

	list := m.currentList()

	switch msg.String() {
	case "q", "ctrl+c":
		m.quitting = true
		m.cfg.Volume = m.player.Volume()
		m.cfg.VisMode = m.vis.Mode
		_ = m.cfg.Save()
		m.player.Close()
		m.cancel() // laufende Commands abbrechen, sonst hängt das Beenden
		return m, tea.Quit

	case "?", "h":
		m.showHelp = true
		return m, nil

	case "up", "k":
		m.moveCursor(-1)
	case "down", "j":
		m.moveCursor(1)
	case "pgup":
		m.moveCursor(-m.listHeight())
	case "pgdown":
		m.moveCursor(m.listHeight())
	case "home", "g":
		m.cursor[m.tab] = 0
	case "end", "G":
		if len(list) > 0 {
			m.cursor[m.tab] = len(list) - 1
		}

	case "tab", "right", "l":
		m.tab = (m.tab + 1) % tabCount
	case "shift+tab", "left":
		m.tab = (m.tab + tabCount - 1) % tabCount
	case "1":
		m.tab = TabStations
	case "2":
		m.tab = TabFavorites
	case "3":
		m.tab = TabHistory
	case "4":
		m.tab = TabResults

	case "enter":
		if len(list) == 0 {
			return m, nil
		}
		return m, m.playIndex(list, m.cursor[m.tab])

	case " ":
		if m.player.State() == audio.StateStopped {
			if len(list) > 0 {
				return m, m.playIndex(list, m.cursor[m.tab])
			}
			return m, nil
		}
		if m.player.TogglePause() {
			m.setStatus("Pause", false)
		} else {
			m.setStatus("Weiter", false)
		}

	case "x":
		m.player.Stop()
		m.hasNow = false
		m.meta = ""
		m.streamInfo = ""
		m.setStatus("Gestoppt", false)

	case "n":
		if m.queueIdx+1 < len(m.queue) {
			return m, m.playIndex(m.queue, m.queueIdx+1)
		}
		m.setStatus("Ende der Liste", false)
	case "p":
		if m.queueIdx > 0 {
			return m, m.playIndex(m.queue, m.queueIdx-1)
		}
		m.setStatus("Anfang der Liste", false)

	case "r":
		if len(list) > 0 {
			i := rand.Intn(len(list))
			m.cursor[m.tab] = i
			return m, m.playIndex(list, i)
		}

	case "+", "=":
		v := m.player.AddVolume(0.05)
		m.cfg.Volume = v
		m.setStatus(fmt.Sprintf("Lautstärke %d%%", int(v*100)), false)
	case "-", "_":
		v := m.player.AddVolume(-0.05)
		m.cfg.Volume = v
		m.setStatus(fmt.Sprintf("Lautstärke %d%%", int(v*100)), false)
	case "m":
		if m.player.ToggleMute() {
			m.setStatus("Stumm", false)
		} else {
			m.setStatus("Ton an", false)
		}

	case "v":
		mode := m.vis.NextMode()
		m.cfg.VisMode = mode
		m.setStatus("Visualizer: "+VisModeNames[mode], false)

	case "f":
		if len(list) == 0 {
			return m, nil
		}
		t := list[m.cursor[m.tab]]
		if m.cfg.ToggleFavorite(t) {
			m.setStatus("★ "+t.Name+" gespeichert", false)
		} else {
			m.setStatus("☆ "+t.Name+" entfernt", false)
		}

	case "d":
		if m.tab == TabFavorites && len(list) > 0 {
			m.cfg.RemoveFavoriteAt(m.cursor[m.tab])
			m.clampCursor()
			m.setStatus("Favorit entfernt", false)
		} else if m.tab == TabHistory {
			m.cfg.ClearHistory()
			m.clampCursor()
			m.setStatus("Verlauf geleert", false)
		}

	case "D":
		if len(list) == 0 {
			return m, nil
		}
		t := list[m.cursor[m.tab]]
		if !t.Downloadable() {
			m.setStatus("Nur YouTube-/Instagram-Titel lassen sich als MP3 herunterladen", true)
			return m, nil
		}
		if !sources.HasYtDlp() {
			m.setStatus(sources.ErrNoYtDlp.Error(), true)
			return m, nil
		}
		m.loading = true
		m.loadingText = "lade MP3 herunter"
		return m, m.downloadMP3(t)

	case "V":
		if len(list) == 0 {
			return m, nil
		}
		t := list[m.cursor[m.tab]]
		if !t.Downloadable() {
			m.setStatus("Nur YouTube-/Instagram-Titel lassen sich als Video herunterladen", true)
			return m, nil
		}
		if !sources.HasYtDlp() {
			m.setStatus(sources.ErrNoYtDlp.Error(), true)
			return m, nil
		}
		m.qualityTrack = t
		m.qualityCursor = 0
		m.qualityPicking = true
		return m, nil

	case "R":
		if m.player.IsRecording() {
			if path := m.player.StopRecording(); path != "" {
				m.setStatus("Aufnahme gespeichert: "+path, false)
			}
			return m, nil
		}
		if m.player.State() == audio.StateStopped {
			m.setStatus("Nichts spielt gerade – nichts zum Aufnehmen", true)
			return m, nil
		}
		path := filepath.Join(config.DownloadDir(), recordingFileName(m.nowPlaying))
		if err := m.player.StartRecording(path); err != nil {
			m.setStatus("Aufnahme fehlgeschlagen: "+err.Error(), true)
			return m, nil
		}
		m.setStatus("● Aufnahme gestartet: "+m.nowPlaying.Name, false)
		return m, nil

	case "s", "/":
		m.startInput(inputRadio, "Radio suchen: ")
	case "y":
		if !sources.HasYtDlp() {
			m.setStatus(sources.ErrNoYtDlp.Error(), true)
			return m, nil
		}
		m.startInput(inputYouTube, "YouTube suchen: ")
	case "o":
		m.startInput(inputURL, "URL oder Suche: ")

	case "t":
		m.loading = true
		m.loadingText = "suche"
		return m, m.topRadio()
	}

	m.clampCursor()
	return m, nil
}

func (m *Model) startInput(mode int, placeholder string) {
	m.inputMode = mode
	m.input.Placeholder = placeholder
	m.input.SetValue("")
	m.input.Focus()
}

// ------------------------------------------------------------------ Aktionen

func (m *Model) searchRadio(q string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(m.ctx, 20*time.Second)
		defer cancel()
		tracks, err := sources.SearchRadio(ctx, q)
		return searchMsg{title: "Radio: " + q, tracks: tracks, err: err}
	}
}

func (m *Model) topRadio() tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(m.ctx, 20*time.Second)
		defer cancel()
		tracks, err := sources.TopRadio(ctx)
		return searchMsg{title: "Top 100 weltweit", tracks: tracks, err: err}
	}
}

func (m *Model) searchYouTube(q string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(m.ctx, 60*time.Second)
		defer cancel()
		tracks, err := sources.SearchYouTube(ctx, q, 30)
		return searchMsg{title: "YouTube: " + q, tracks: tracks, err: err}
	}
}

// downloadMP3 lädt ein YouTube-Video im Hintergrund als MP3 herunter.
func (m *Model) downloadMP3(t core.Track) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(m.ctx, 5*time.Minute)
		defer cancel()
		path, err := sources.DownloadMP3(ctx, t.URL, config.DownloadDir())
		if err != nil {
			return statusMsg{"MP3-Download fehlgeschlagen: " + err.Error(), true}
		}
		return statusMsg{"MP3 gespeichert: " + path, false}
	}
}

// downloadVideo lädt ein YouTube-Video im Hintergrund in der gewählten Qualität herunter.
func (m *Model) downloadVideo(t core.Track, q videoQuality) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(m.ctx, 20*time.Minute)
		defer cancel()
		path, err := sources.DownloadVideo(ctx, t.URL, config.VideoDownloadDir(), q.Format)
		if err != nil {
			return statusMsg{"Video-Download fehlgeschlagen: " + err.Error(), true}
		}
		return statusMsg{"Video gespeichert: " + path, false}
	}
}

// handleOpen verarbeitet eine URL oder – falls es keine ist – eine Suche.
func (m *Model) handleOpen(s string) tea.Cmd {
	s = strings.TrimSpace(s)
	switch {
	case sources.IsPlaylistURL(s):
		m.loading = true
		m.loadingText = "lade playlist"
		return func() tea.Msg {
			ctx, cancel := context.WithTimeout(m.ctx, 90*time.Second)
			defer cancel()
			tracks, err := sources.ExpandPlaylist(ctx, s)
			return searchMsg{title: "YouTube-Playlist", tracks: tracks, err: err, focus: true}
		}
	case sources.IsYouTubeURL(s):
		if !sources.HasYtDlp() {
			return func() tea.Msg { return statusMsg{sources.ErrNoYtDlp.Error(), true} }
		}
		t := core.Track{Kind: core.KindYouTube, Name: "YouTube-Titel", URL: s}
		return m.openSingleTrack(t)
	case sources.IsInstagramURL(s):
		if !sources.HasYtDlp() {
			return func() tea.Msg { return statusMsg{sources.ErrNoYtDlp.Error(), true} }
		}
		t := core.Track{Kind: core.KindInstagram, Name: "Instagram-Video", URL: s}
		return m.openSingleTrack(t)
	case strings.HasPrefix(s, "http://"), strings.HasPrefix(s, "https://"):
		t := core.Track{Kind: core.KindRadio, Name: shortURLName(s), URL: s}
		return m.playIndex([]core.Track{t}, 0)
	case strings.HasPrefix(s, "/"), strings.HasPrefix(s, "~"), strings.HasPrefix(s, "./"):
		t := core.Track{Kind: core.KindFile, Name: shortURLName(s), URL: s}
		return m.playIndex([]core.Track{t}, 0)
	default:
		m.loading = true
		m.loadingText = "suche"
		return m.searchRadio(s)
	}
}

// playIndex startet den Eintrag idx aus list und macht list zur Warteschlange.
// openSingleTrack spielt einen direkt per URL geöffneten Titel und legt ihn
// zugleich als einzigen Eintrag im Reiter "SUCHE" ab, damit D/V/f sofort auf
// ihn wirken, ohne dass man erst manuell zum Verlauf wechseln muss.
func (m *Model) openSingleTrack(t core.Track) tea.Cmd {
	m.results = []core.Track{t}
	m.resultsTitle = t.Name
	m.tab = TabResults
	m.cursor[TabResults] = 0
	m.offset[TabResults] = 0
	return m.playIndex(m.results, 0)
}

func (m *Model) playIndex(list []core.Track, idx int) tea.Cmd {
	if idx < 0 || idx >= len(list) {
		return nil
	}
	t := list[idx]
	m.loading = false
	m.queue = list
	m.queueIdx = idx
	m.nowPlaying = t
	m.hasNow = true
	m.meta = ""
	m.streamInfo = ""
	m.marquee = 0

	src := audio.Source{Name: t.Name, URL: t.URL, Live: t.Live()}
	if t.Downloadable() {
		if !sources.HasYtDlp() {
			return func() tea.Msg { return statusMsg{sources.ErrNoYtDlp.Error(), true} }
		}
		src.URL = ""
		src.Feeder = sources.YouTubeFeeder(t.URL)
	}
	m.player.Play(src)
	m.cfg.AddHistory(t)
	m.setStatus("▶ "+t.Name, false)
	return nil
}

// -------------------------------------------------------------------- Listen

func (m *Model) currentList() []core.Track {
	favs, hist := m.cfg.Snapshot()
	switch m.tab {
	case TabFavorites:
		return favs
	case TabHistory:
		return hist
	case TabResults:
		return m.results
	default:
		return m.stations
	}
}

func (m *Model) moveCursor(d int) {
	list := m.currentList()
	if len(list) == 0 {
		m.cursor[m.tab] = 0
		return
	}
	c := m.cursor[m.tab] + d
	if c < 0 {
		c = 0
	}
	if c >= len(list) {
		c = len(list) - 1
	}
	m.cursor[m.tab] = c
}

func (m *Model) clampCursor() {
	list := m.currentList()
	if len(list) == 0 {
		m.cursor[m.tab] = 0
		m.offset[m.tab] = 0
		return
	}
	if m.cursor[m.tab] >= len(list) {
		m.cursor[m.tab] = len(list) - 1
	}
	if m.cursor[m.tab] < 0 {
		m.cursor[m.tab] = 0
	}
}

func (m *Model) setStatus(text string, isErr bool) {
	m.statusText = text
	m.statusErr = isErr
	d := 4 * time.Second
	if isErr {
		d = 8 * time.Second
	}
	m.statusUntil = time.Now().Add(d)
}

// recordingFileName baut einen dateisystemsicheren Namen für eine Aufnahme
// aus Titel/Sendername und Zeitstempel.
func recordingFileName(t core.Track) string {
	name := strings.TrimSpace(t.Name)
	if name == "" {
		name = "Aufnahme"
	}
	r := strings.NewReplacer("/", "-", "\\", "-", ":", "-", "*", "", "?", "", "\"", "", "<", "", ">", "", "|", "-")
	name = r.Replace(name)
	if len(name) > 80 {
		name = name[:80]
	}
	return "REC " + name + " " + time.Now().Format("2006-01-02 15-04-05") + ".mp3"
}

func shortURLName(s string) string {
	s = strings.TrimSuffix(s, "/")
	if i := strings.LastIndex(s, "/"); i >= 0 && i < len(s)-1 {
		return s[i+1:]
	}
	return s
}
