// CLIRadio – ein Terminal-Player für Radiostreams und YouTube-Musik
// mit farbigem Echtzeit-Spektrumanalyzer.
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/martinbundschuh/cliradio/internal/audio"
	"github.com/martinbundschuh/cliradio/internal/config"
	"github.com/martinbundschuh/cliradio/internal/sources"
	"github.com/martinbundschuh/cliradio/internal/ui"
)

const version = "1.5.2"

func main() {
	var (
		showVersion = flag.Bool("version", false, "Version anzeigen")
		listSinks   = flag.Bool("devices", false, "verfügbare ffmpeg-Audioausgaben anzeigen")
		sink        = flag.String("out", "", "Audioausgabe erzwingen (audiotoolbox|pulse|alsa|sdl)")
		vol         = flag.Float64("volume", -1, "Startlautstärke 0.0 – 1.5")
	)
	flag.Usage = usage
	flag.Parse()

	if *showVersion {
		fmt.Println("CLIRadio " + version + " – entwickelt von Martin Bundschuh & Gerhard Strassegger")
		return
	}
	if *listSinks {
		printDevices()
		return
	}

	if _, err := exec.LookPath("ffmpeg"); err != nil {
		fatal("ffmpeg wird benötigt.\n  macOS:  brew install ffmpeg\n  Linux:  sudo apt install ffmpeg")
	}

	cfg := config.Load()
	if *sink != "" {
		cfg.AudioOut = *sink
	}
	if *vol >= 0 {
		cfg.Volume = *vol
	}

	player, err := audio.NewPlayer()
	if err != nil {
		fatal(err.Error())
	}
	if cfg.AudioOut != "" {
		player.SetSink(cfg.AudioOut)
	}
	defer player.Close()

	autoplay := strings.TrimSpace(strings.Join(flag.Args(), " "))

	m := ui.New(cfg, player, autoplay, version)
	// Bewusst ohne Mausunterstützung: sonst lässt sich im Terminal nichts
	// mehr markieren und kopieren.
	prog := tea.NewProgram(m, tea.WithAltScreen())

	if _, err := prog.Run(); err != nil {
		player.Close()
		fatal(err.Error())
	}
	player.Close()
}

func printDevices() {
	out, _ := exec.Command("ffmpeg", "-hide_banner", "-devices").CombinedOutput()
	fmt.Println(string(out))
	p, err := audio.NewPlayer()
	if err == nil {
		fmt.Println("Gewählte Ausgabe:", p.Sink())
		p.Close()
	}
	if sources.HasYtDlp() {
		fmt.Println("yt-dlp: gefunden ✔")
	} else {
		fmt.Println("yt-dlp: fehlt ✖  (brew install yt-dlp)")
	}
}

func usage() {
	fmt.Fprintf(os.Stderr, `CLIRadio %s – Radio & YouTube im Terminal

  cliradio                       Oberfläche starten
  cliradio <Suchbegriff>         starten und direkt nach Sendern suchen
  cliradio <Stream-URL>          Stream direkt abspielen
  cliradio <YouTube-URL>         YouTube-Video oder -Playlist abspielen

Optionen:
`, version)
	flag.PrintDefaults()
	fmt.Fprint(os.Stderr, `
Voraussetzungen:
  ffmpeg   (Pflicht)   brew install ffmpeg
  yt-dlp   (YouTube)   brew install yt-dlp
`)
}

func fatal(msg string) {
	fmt.Fprintln(os.Stderr, "CLIRadio: "+msg)
	os.Exit(1)
}
