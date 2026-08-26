package ui

import (
	"fmt"
	"math"
	"os"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// ---------------------------------------------------------------- Farbhelfer

// RGB ist eine simple Farbe.
type RGB struct{ R, G, B uint8 }

// HSV wandelt Farbton (0..360), Sättigung und Helligkeit (0..1) in RGB.
func HSV(h, s, v float64) RGB {
	h = math.Mod(math.Mod(h, 360)+360, 360)
	c := v * s
	x := c * (1 - math.Abs(math.Mod(h/60, 2)-1))
	m := v - c
	var r, g, b float64
	switch {
	case h < 60:
		r, g, b = c, x, 0
	case h < 120:
		r, g, b = x, c, 0
	case h < 180:
		r, g, b = 0, c, x
	case h < 240:
		r, g, b = 0, x, c
	case h < 300:
		r, g, b = x, 0, c
	default:
		r, g, b = c, 0, x
	}
	return RGB{
		R: uint8((r + m) * 255),
		G: uint8((g + m) * 255),
		B: uint8((b + m) * 255),
	}
}

// Hex liefert die Farbe als #rrggbb.
func (c RGB) Hex() string { return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B) }

const ansiReset = "\x1b[0m"

// Farbtiefe des Terminals
const (
	colorNone = iota
	color256
	colorTrue
)

var colorDepth = detectColorDepth()

func detectColorDepth() int {
	if os.Getenv("NO_COLOR") != "" {
		return colorNone
	}
	switch strings.ToLower(os.Getenv("COLORTERM")) {
	case "truecolor", "24bit":
		return colorTrue
	}
	term := os.Getenv("TERM")
	switch {
	case term == "" || term == "dumb":
		return colorNone
	case strings.Contains(term, "truecolor"), strings.Contains(term, "direct"):
		return colorTrue
	case strings.Contains(term, "kitty"), strings.Contains(term, "alacritty"),
		strings.Contains(term, "wezterm"), strings.Contains(term, "ghostty"):
		return colorTrue
	default:
		return color256
	}
}

// FG liefert die passende ANSI-Vordergrundsequenz für die Terminalfarbtiefe.
func (c RGB) FG() string {
	switch colorDepth {
	case colorNone:
		return ""
	case colorTrue:
		return "\x1b[38;2;" + itoa(int(c.R)) + ";" + itoa(int(c.G)) + ";" + itoa(int(c.B)) + "m"
	default:
		return "\x1b[38;5;" + itoa(c.xterm256()) + "m"
	}
}

// xterm256 bildet die Farbe auf die 256-Farben-Palette ab.
func (c RGB) xterm256() int {
	r, g, b := int(c.R), int(c.G), int(c.B)
	// Graustufen gesondert behandeln – sie sind im Würfel schlecht getroffen
	if absInt(r-g) < 10 && absInt(g-b) < 10 && absInt(r-b) < 10 {
		if r < 8 {
			return 16
		}
		if r > 248 {
			return 231
		}
		return 232 + (r-8)*24/247
	}
	idx := func(v int) int {
		if v < 48 {
			return 0
		}
		if v < 115 {
			return 1
		}
		return (v - 35) / 40
	}
	return 16 + 36*idx(r) + 6*idx(g) + idx(b)
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	var buf [4]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	return string(buf[i:])
}

// RainbowText färbt jedes Zeichen entlang eines Farbverlaufs ein.
func RainbowText(s string, phase float64, spread float64) string {
	runes := []rune(s)
	var b strings.Builder
	b.Grow(len(runes) * 22)
	n := float64(len(runes))
	if n == 0 {
		return ""
	}
	for i, r := range runes {
		if r == ' ' {
			b.WriteRune(r)
			continue
		}
		h := phase*60 + float64(i)/n*spread
		b.WriteString(HSV(h, 0.85, 1).FG())
		b.WriteRune(r)
	}
	b.WriteString(ansiReset)
	return b.String()
}

// ---------------------------------------------------------------- Palette

var (
	colBg      = lipgloss.Color("#12101c")
	colPanel   = lipgloss.Color("#1c1930")
	colText    = lipgloss.Color("#e6e2f5")
	colDim     = lipgloss.Color("#7d76a3")
	colDimmer  = lipgloss.Color("#4d4870")
	colAccent  = lipgloss.Color("#ff5fd2")
	colAccent2 = lipgloss.Color("#5ff0d8")
	colAccent3 = lipgloss.Color("#ffd166")
	colOK      = lipgloss.Color("#7bf59a")
	colErr     = lipgloss.Color("#ff6b8b")
	colYT      = lipgloss.Color("#ff4d5a")
	colFM      = lipgloss.Color("#5fb8ff")
	colIG      = lipgloss.Color("#e1306c")
)

var (
	styTitle = lipgloss.NewStyle().Bold(true)

	styPanel = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colDimmer).
			Padding(0, 1)

	styDim    = lipgloss.NewStyle().Foreground(colDim)
	styDimmer = lipgloss.NewStyle().Foreground(colDimmer)
	styText   = lipgloss.NewStyle().Foreground(colText)
	styAccent = lipgloss.NewStyle().Foreground(colAccent).Bold(true)
	styCyan   = lipgloss.NewStyle().Foreground(colAccent2)
	styGold   = lipgloss.NewStyle().Foreground(colAccent3)
	styOK     = lipgloss.NewStyle().Foreground(colOK)
	styErr    = lipgloss.NewStyle().Foreground(colErr)

	stySelected = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#15122a")).
			Background(colAccent).
			Bold(true)

	styPlayingRow = lipgloss.NewStyle().Foreground(colAccent2).Bold(true)

	styTabActive = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#15122a")).
			Background(colAccent2).
			Bold(true).
			Padding(0, 1)

	styTabIdle = lipgloss.NewStyle().
			Foreground(colDim).
			Padding(0, 1)

	styBadgeFM = lipgloss.NewStyle().Foreground(colFM).Bold(true)
	styBadgeYT = lipgloss.NewStyle().Foreground(colYT).Bold(true)
	styBadgeIG = lipgloss.NewStyle().Foreground(colIG).Bold(true)

	styKey  = lipgloss.NewStyle().Foreground(colAccent3).Bold(true)
	styHelp = lipgloss.NewStyle().Foreground(colDim)
)

// truncate kürzt einen String auf n sichtbare Zeichen.
func truncate(s string, n int) string {
	if n <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	if n == 1 {
		return "…"
	}
	return string(r[:n-1]) + "…"
}

// padTo füllt einen String rechts auf n Zeichen auf.
func padTo(s string, n int) string {
	w := lipgloss.Width(s)
	if w >= n {
		return s
	}
	return s + strings.Repeat(" ", n-w)
}
