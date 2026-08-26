package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/martinbundschuh/cliradio/internal/audio"
	"github.com/martinbundschuh/cliradio/internal/config"
	"github.com/martinbundschuh/cliradio/internal/core"
)

func configHint() string { return config.Dir() }

var spinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

// layout verteilt die verfügbare Höhe auf Visualizer und Liste.
func (m *Model) layout() (visH, listH int) {
	const chrome = 8 // Kopf, Now-Playing, Meter, Tabs, Fußzeile, Abstände
	avail := m.height - chrome
	if avail < 4 {
		return maxi(avail, 3), 0
	}
	visH = m.height / 3
	if visH > 12 {
		visH = 12
	}
	if visH < 7 {
		visH = 7
	}
	listH = avail - visH
	if listH < 4 {
		listH = 4
		visH = avail - listH
		if visH < 3 {
			visH = 3
		}
	}
	return visH, listH
}

func (m *Model) listHeight() int {
	_, l := m.layout()
	return l
}

// View rendert die gesamte Oberfläche.
func (m *Model) View() string {
	if m.quitting {
		return ""
	}
	if !m.ready || m.width < 30 || m.height < 14 {
		return "\n  CLIRadio – bitte das Terminalfenster vergrößern (min. 60×18) …\n"
	}
	if m.showHelp {
		return m.helpView()
	}
	if m.qualityPicking {
		return m.qualityView()
	}

	inner := m.width - 4
	if inner < 20 {
		inner = 20
	}
	visH, listH := m.layout()

	var b strings.Builder
	b.WriteString(m.headerView(inner))
	b.WriteByte('\n')
	b.WriteString(m.nowPlayingView(inner))
	b.WriteByte('\n')
	b.WriteString(m.vis.Render(m.player.Analyzer(), inner, visH, m.player.State() == audio.StatePlaying))
	b.WriteByte('\n')
	b.WriteString(m.meterView(inner))
	b.WriteByte('\n')
	b.WriteString(m.tabsView(inner))
	b.WriteByte('\n')
	b.WriteString(m.listView(inner, listH))
	b.WriteByte('\n')
	b.WriteString(m.footerView(inner))

	return lipgloss.NewStyle().Padding(0, 2).Render(b.String())
}

// ------------------------------------------------------------------- Kopf

func (m *Model) headerView(w int) string {
	phase := float64(m.frame) * 0.05
	logo := RainbowText("▄▀ C L I R A D I O ▀▄", phase, 320)

	st := m.player.State()
	var badge string
	switch st {
	case audio.StatePlaying:
		badge = styOK.Render("▶ PLAY")
	case audio.StatePaused:
		badge = styGold.Render("⏸ PAUSE")
	case audio.StateBuffering:
		badge = styCyan.Render(spinnerFrames[m.frame/3%len(spinnerFrames)] + " BUFFER")
	case audio.StateError:
		badge = styErr.Render("✖ FEHLER")
	default:
		badge = styDim.Render("■ STOP")
	}

	right := badge
	if m.player.IsRecording() {
		right += "  " + styErr.Render("● REC")
	}
	if m.hasNow {
		el := m.player.Elapsed()
		if m.nowPlaying.Live() {
			right += styDim.Render("  ● LIVE ") + styText.Render(fmtDur(int(el.Seconds())))
		} else {
			right += styDim.Render("  ") + styText.Render(
				fmtDur(int(el.Seconds()))+" / "+core.FormatDuration(m.nowPlaying.Duration))
		}
	}
	right += styDimmer.Render("  │ ") + styDim.Render(VisModeNames[m.vis.Mode])

	ver := ""
	if m.version != "" {
		ver = styDimmer.Render(" v" + m.version)
	}
	byline := styDimmer.Render("  --by Martin Bundschuh & Gerhard Strassegger, SeeBubble Media FlexCo")

	lw := lipgloss.Width(logo)
	vw := lipgloss.Width(ver)
	bw := lipgloss.Width(byline)
	rw := lipgloss.Width(right)
	gap := w - lw - vw - bw - rw
	if gap < 1 {
		byline = ""
		bw = 0
		gap = w - lw - vw - rw
	}
	if gap < 1 {
		gap = 1
		right = ""
	}
	return logo + ver + byline + strings.Repeat(" ", gap) + right
}

// --------------------------------------------------------------- Now Playing

func (m *Model) nowPlayingView(w int) string {
	if !m.hasNow {
		return styDimmer.Render(padTo("  ♪  nichts ausgewählt – Enter zum Abspielen, s für Radiosuche, y für YouTube", w))
	}

	badge := styBadgeFM.Render("[FM]")
	if m.nowPlaying.Kind == core.KindYouTube {
		badge = styBadgeYT.Render("[YT]")
	} else if m.nowPlaying.Kind == core.KindInstagram {
		badge = styBadgeIG.Render("[IG]")
	} else if m.nowPlaying.Kind == core.KindFile {
		badge = styDim.Render("[FILE]")
	}

	title := m.nowPlaying.Name
	line := badge + " " + styAccent.Render(truncate(title, 34))

	if m.meta != "" {
		avail := w - lipgloss.Width(line) - 5
		if avail > 8 {
			line += styDimmer.Render("  ♫  ") + styCyan.Render(marquee(m.meta, avail, m.marquee))
		}
	} else if m.streamInfo != "" {
		avail := w - lipgloss.Width(line) - 5
		if avail > 8 {
			line += styDimmer.Render("  ·  ") + styDim.Render(truncate(m.streamInfo, avail))
		}
	}

	if m.cfg.IsFavorite(m.nowPlaying) {
		line += styGold.Render("  ★")
	}
	return padTo(line, w)
}

// ------------------------------------------------------------------- Meter

func (m *Model) meterView(w int) string {
	vol := m.player.Volume()
	muted := m.player.Muted()

	const volCells = 14
	filled := int(vol / 1.5 * volCells)
	var vb strings.Builder
	for i := 0; i < volCells; i++ {
		if i < filled {
			c := HSV(150-float64(i)/volCells*150, 0.85, 1)
			if muted {
				c = HSV(0, 0, 0.35)
			}
			vb.WriteString(c.FG())
			vb.WriteRune('▰')
		} else {
			vb.WriteString(HSV(0, 0, 0.22).FG())
			vb.WriteRune('▱')
		}
	}
	vb.WriteString(ansiReset)

	label := "VOL"
	if muted {
		label = "MUTE"
	}
	left := styDim.Render(padTo(label, 5)) + vb.String() + styText.Render(fmt.Sprintf(" %3d%%", int(vol*100)))

	// Stereo-Pegel
	l, r := m.player.Analyzer().Levels()
	right := styDim.Render("L") + levelBar(l, 12) + styDim.Render(" R") + levelBar(r, 12)

	if m.streamInfo != "" && m.meta != "" {
		right = styDimmer.Render(truncate(m.streamInfo, 30)) + "  " + right
	}

	gap := w - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 1 {
		gap = 1
		right = ""
		gap = w - lipgloss.Width(left)
		if gap < 0 {
			gap = 0
		}
	}
	return left + strings.Repeat(" ", gap) + right
}

func levelBar(v float64, n int) string {
	filled := int(v * float64(n))
	var b strings.Builder
	for i := 0; i < n; i++ {
		if i < filled {
			b.WriteString(HSV(140-float64(i)/float64(n)*140, 0.9, 1).FG())
			b.WriteRune('▮')
		} else {
			b.WriteString(HSV(0, 0, 0.2).FG())
			b.WriteRune('▯')
		}
	}
	b.WriteString(ansiReset)
	return b.String()
}

// -------------------------------------------------------------------- Tabs

func (m *Model) tabsView(w int) string {
	favs, hist := m.cfg.Snapshot()
	counts := [tabCount]int{len(m.stations), len(favs), len(hist), len(m.results)}

	var parts []string
	for i := 0; i < tabCount; i++ {
		label := fmt.Sprintf("%d %s %d", i+1, tabNames[i], counts[i])
		if i == m.tab {
			parts = append(parts, styTabActive.Render(label))
		} else {
			parts = append(parts, styTabIdle.Render(label))
		}
	}
	row := strings.Join(parts, styDimmer.Render("·"))

	if m.tab == TabResults && m.resultsTitle != "" {
		info := styDim.Render("  " + truncate(m.resultsTitle, 40))
		if lipgloss.Width(row)+lipgloss.Width(info) < w {
			row += info
		}
	}
	return padTo(row, w)
}

// -------------------------------------------------------------------- Liste

func (m *Model) listView(w, h int) string {
	if h <= 0 {
		return ""
	}
	list := m.currentList()
	cur := m.cursor[m.tab]

	// Scroll-Fenster nachführen
	off := m.offset[m.tab]
	if cur < off {
		off = cur
	}
	if cur >= off+h {
		off = cur - h + 1
	}
	if off < 0 {
		off = 0
	}
	if off > maxi(len(list)-h, 0) {
		off = maxi(len(list)-h, 0)
	}
	m.offset[m.tab] = off

	var rows []string
	if len(list) == 0 {
		rows = append(rows, styDimmer.Render(emptyHint(m.tab)))
	}

	nameW := w * 45 / 100
	if nameW < 14 {
		nameW = 14
	}
	subW := maxi(w-nameW-10, 4)

	for i := off; i < len(list) && i-off < h; i++ {
		t := list[i]
		sel := i == cur
		playing := m.hasNow && t.Same(m.nowPlaying)

		markerCh := " "
		if playing {
			markerCh = playMarker(m.frame)
		}
		starCh := " "
		if m.cfg.IsFavorite(t) {
			starCh = "★"
		}
		badgeTxt := "FM"
		switch t.Kind {
		case core.KindYouTube:
			badgeTxt = "YT"
		case core.KindInstagram:
			badgeTxt = "IG"
		case core.KindFile:
			badgeTxt = "··"
		}

		name := padTo(truncate(t.Name, nameW), nameW)
		sub := truncate(t.Subtitle(), subW)

		if sel {
			plain := " " + starCh + " " + markerCh + " " + badgeTxt + " " + name + " " + sub
			rows = append(rows, stySelected.Render(padTo(truncate(plain, w), w)))
			continue
		}

		badge := styBadgeFM.Render(badgeTxt)
		if t.Kind == core.KindYouTube {
			badge = styBadgeYT.Render(badgeTxt)
		} else if t.Kind == core.KindInstagram {
			badge = styBadgeIG.Render(badgeTxt)
		} else if t.Kind == core.KindFile {
			badge = styDimmer.Render(badgeTxt)
		}
		nameStyled := styText.Render(name)
		subStyled := styDim.Render(sub)
		if playing {
			nameStyled = styPlayingRow.Render(name)
			subStyled = styDim.Render(sub)
		}
		line := " " + styGold.Render(starCh) + " " + styCyan.Render(markerCh) + " " +
			badge + " " + nameStyled + " " + subStyled
		rows = append(rows, padTo(truncate2(line, w), w))
	}

	for len(rows) < h {
		rows = append(rows, strings.Repeat(" ", w))
	}
	return strings.Join(rows, "\n")
}

func playMarker(frame int) string {
	f := []string{"▸", "▹", "▸", "▪"}
	return f[frame/6%len(f)]
}

func emptyHint(tab int) string {
	switch tab {
	case TabFavorites:
		return "  Noch keine Favoriten – mit  f  einen Eintrag markieren."
	case TabHistory:
		return "  Verlauf ist leer."
	case TabResults:
		return "  Noch nichts gesucht –  s  Radio,  y  YouTube,  t  Top 100."
	default:
		return "  Keine Sender."
	}
}

// ----------------------------------------------------------------- Fußzeile

func (m *Model) footerView(w int) string {
	if m.inputMode != inputNone {
		prompt := styAccent.Render(m.input.Placeholder)
		return padTo(prompt+styText.Render(m.input.Value())+styAccent.Render("▌"), w)
	}

	if m.loading {
		label := m.loadingText
		if label == "" {
			label = "suche"
		}
		return padTo(styCyan.Render(spinnerFrames[m.frame/3%len(spinnerFrames)]+" "+label+" …"), w)
	}

	if m.statusText != "" {
		s := styOK
		icon := "✔ "
		if m.statusErr {
			s = styErr
			icon = "✖ "
		}
		return padTo(s.Render(icon+truncate(m.statusText, w-3)), w)
	}

	keys := []struct{ k, d string }{
		{"↵", "play"}, {"space", "pause"}, {"s", "radio"}, {"y", "yt"},
		{"D", "mp3"}, {"V", "video"}, {"R", "rec"},
		{"o", "url"}, {"f", "★"}, {"v", "vis"}, {"±", "vol"}, {"?", "hilfe"}, {"q", "ende"},
	}
	var parts []string
	for _, kk := range keys {
		parts = append(parts, styKey.Render(kk.k)+styHelp.Render(" "+kk.d))
	}
	line := strings.Join(parts, styDimmer.Render(" · "))
	return padTo(truncate2(line, w), w)
}

// -------------------------------------------------------------------- Hilfe

func (m *Model) helpView() string {
	phase := float64(m.frame) * 0.05
	rows := [][2]string{
		{"↑ ↓ / j k", "Auswahl bewegen"},
		{"PgUp PgDn", "seitenweise blättern"},
		{"Enter", "Auswahl abspielen"},
		{"Leertaste", "Pause / Fortsetzen"},
		{"x", "Wiedergabe stoppen"},
		{"n / p", "nächster / vorheriger Titel der Liste"},
		{"r", "zufälliger Eintrag"},
		{"", ""},
		{"s  oder  /", "Radiosender suchen (Radio-Browser)"},
		{"y", "YouTube durchsuchen (yt-dlp)"},
		{"o", "URL oder Playlist öffnen"},
		{"t", "Top-100-Sender weltweit laden"},
		{"", ""},
		{"1 2 3 4 / Tab", "Reiter wechseln"},
		{"f", "Favorit an/aus"},
		{"d", "Favorit löschen / Verlauf leeren"},
		{"D", "YouTube-Titel als MP3 herunterladen"},
		{"V", "YouTube-Titel als Video herunterladen (Qualität wählen)"},
		{"R", "laufendes Audio als MP3 mitschneiden (an/aus)"},
		{"", ""},
		{"+ / -", "Lautstärke"},
		{"m", "stumm schalten"},
		{"v", "Visualizer-Modus wechseln"},
		{"", ""},
		{"? / h", "diese Hilfe"},
		{"q", "beenden"},
	}

	var b strings.Builder
	b.WriteString(RainbowText("  ▄▀ C L I R A D I O ▀▄   Tastenkürzel", phase, 300))
	b.WriteString("\n\n")
	for _, r := range rows {
		if r[0] == "" {
			b.WriteString("\n")
			continue
		}
		b.WriteString("   " + styKey.Render(padTo(r[0], 15)) + styText.Render(r[1]) + "\n")
	}
	b.WriteString("\n   " + styDim.Render("Version: ") + styCyan.Render("v"+m.version))
	b.WriteString("   " + styDim.Render("Audioausgabe: ") + styCyan.Render(m.player.Sink()))
	b.WriteString("   " + styDim.Render("Config: ") + styCyan.Render(configHint()))
	b.WriteString("\n\n   " + styDimmer.Render("entwickelt von Martin Bundschuh & Gerhard Strassegger"))
	b.WriteString("\n   " + styDimmer.Render("beliebige Taste schließt die Hilfe"))

	return lipgloss.NewStyle().Padding(1, 2).Render(b.String())
}

// ------------------------------------------------------------- Qualitätswahl

func (m *Model) qualityView() string {
	phase := float64(m.frame) * 0.05

	var b strings.Builder
	b.WriteString(RainbowText("  ▄▀ C L I R A D I O ▀▄   Video-Qualität", phase, 300))
	b.WriteString("\n\n   " + styText.Render(truncate(m.qualityTrack.Name, 70)) + "\n\n")

	for i, q := range videoQualities {
		line := "   " + q.Label
		if i == m.qualityCursor {
			b.WriteString(styAccent.Render("   ▸ "+q.Label) + "\n")
		} else {
			b.WriteString(styText.Render(line) + "\n")
		}
	}

	b.WriteString("\n   " + styDim.Render("Ziel: ") + styCyan.Render(config.VideoDownloadDir()))
	b.WriteString("\n\n   " + styDimmer.Render("↑↓ auswählen · Enter herunterladen · Esc abbrechen"))

	return lipgloss.NewStyle().Padding(1, 2).Render(b.String())
}

// ------------------------------------------------------------------ Helfer

// marquee lässt Text durchlaufen, wenn er zu lang ist.
func marquee(s string, w, frame int) string {
	r := []rune(s)
	if len(r) <= w {
		return s
	}
	pad := "   ✦   "
	full := append(r, []rune(pad)...)
	step := frame / 4 % len(full)
	out := make([]rune, 0, w)
	for i := 0; i < w; i++ {
		out = append(out, full[(step+i)%len(full)])
	}
	return string(out)
}

// truncate2 kürzt unter Berücksichtigung von ANSI-Sequenzen.
func truncate2(s string, w int) string {
	if lipgloss.Width(s) <= w {
		return s
	}
	var b strings.Builder
	visible := 0
	inEsc := false
	for _, r := range s {
		if r == '\x1b' {
			inEsc = true
			b.WriteRune(r)
			continue
		}
		if inEsc {
			b.WriteRune(r)
			if r == 'm' {
				inEsc = false
			}
			continue
		}
		if visible >= w-1 {
			break
		}
		b.WriteRune(r)
		visible++
	}
	b.WriteString("…" + ansiReset)
	return b.String()
}

func fmtDur(sec int) string {
	if sec < 0 {
		sec = 0
	}
	return fmt.Sprintf("%d:%02d", sec/60, sec%60)
}
