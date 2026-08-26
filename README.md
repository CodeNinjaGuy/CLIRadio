# CLIRadio

Ein Terminal-Player für **Radiostreams**, **YouTube-Musik** und **Instagram-Videos** – im Geist von
Winamp/CLIAMP, aber mit einem echten, farbigen Spektrumanalyzer: Die Balken
zeigen wirklich die Musik, die gerade läuft (FFT über das dekodierte PCM), nicht
irgendeine Animation.

```
▄▀ C L I R A D I O ▀▄                                  ▶ PLAY  ● LIVE 12:04  │ BALKEN
[FM] SomaFM · Groove Salad   ♫  Bonobo — Kong (Album Version)   ★

        ▂▂ ▅▅ ██ ██ ▇▇ ▆▆ ██ ██ ▅▅ ▃▃ ▂▂ ▄▄ ▆▆ ▃▃ ▁▁
VOL  ▰▰▰▰▰▰▰▰▱▱▱▱▱▱  80%      MP3 · 44100 Hz · stereo   L▮▮▮▮▮▯▯▯  R▮▮▮▮▯▯▯▯
 1 SENDER 40 · 2 FAVORITEN 3 · 3 VERLAUF 12 · 4 SUCHE 0
```

## Was drin ist

- **Echter Equalizer** – 2048-Punkt-FFT mit Hann-Fenster, logarithmische
  Bandaufteilung (32 Hz – 16 kHz), schneller Attack, weicher Decay,
  Peak-Caps mit Schwerkraft.
- **Vier Visualizer-Modi** (Taste `v`): Balken · Spiegel · Welle (Oszilloskop) ·
  Spektrogramm – alle in Regenbogenfarben, animiert.
- **40 vorkonfigurierte Sender** (DACH + international) plus Suche über die
  [Radio-Browser-API](https://www.radio-browser.info/) mit ~50.000 Sendern.
- **YouTube-Suche, -Videos und -Playlists** über `yt-dlp`.
- **Instagram-Videos** (Reels, Posts, IGTV) direkt per URL abspielen oder herunterladen.
- **MP3-Download** (`D`) und **Video-Download mit Qualitätswahl** (`V`) für YouTube-
  und Instagram-Links.
- **Live-Aufnahme** (`R`) – schneidet das gerade laufende Audio (Radio, YouTube,
  Datei) parallel als MP3 mit.
- **Now Playing** – ICY-Metadaten aus dem Stream (aktueller Songtitel) mit
  Laufschrift.
- **Favoriten & Verlauf**, gespeichert in `~/.config/cliradio/config.json`.
- **Kein cgo, keine Audio-Bibliothek.** Die Soundkarte wird über ffmpeg selbst
  bedient – das Programm baut überall ohne Xcode/ALSA-Header.

## Voraussetzungen

| Werkzeug | Pflicht | Installation (macOS)  | Installation (Linux)          | Installation (Windows) |
|----------|---------|-----------------------|--------------------------------|-------------------------|
| Go ≥ 1.24 | zum Bauen | `brew install go`   | `apt install golang`          | `winget install GoLang.Go` |
| ffmpeg + ffplay | ja | `brew install ffmpeg` | `apt install ffmpeg`   | `winget install Gyan.FFmpeg` |
| yt-dlp   | nur für YouTube/Instagram | `brew install yt-dlp` | `apt install yt-dlp`  | `winget install yt-dlp.yt-dlp` |

Unter Windows bedient **ffplay** (Teil jeder ffmpeg-Distribution) die
Soundkarte, da ffmpeg dort selbst kein Audio-Ausgabegerät hat – CLIRadio
erkennt und nutzt es automatisch, sofern es im `PATH` liegt.

## Bauen & starten

```bash
cd CLIRadio
go mod tidy          # lädt die Abhängigkeiten (bubbletea, lipgloss, bubbles)
go build -o cliradio .
./cliradio
```

Oder kurz: `make run`. Systemweit installieren: `make install`
(landet in `$(go env GOPATH)/bin/cliradio`).

### Aufrufvarianten

```bash
cliradio                              # Oberfläche starten
cliradio "radio paradise"             # starten und direkt Sender suchen
cliradio https://…/stream.mp3         # Stream sofort abspielen
cliradio "https://youtu.be/…"         # YouTube-Video abspielen
cliradio "https://…/playlist?list=…"  # Playlist laden und abspielen
cliradio "https://instagram.com/reel/…"  # Instagram-Reel/-Post abspielen
cliradio -devices                     # verfügbare Audioausgaben anzeigen
cliradio -out audiotoolbox            # Ausgabe erzwingen
```

## Tastenkürzel

| Taste | Funktion |
|-------|----------|
| `↑ ↓` / `j k` | Auswahl bewegen |
| `PgUp` `PgDn` | seitenweise blättern |
| `Enter` | Auswahl abspielen |
| `Leertaste` | Pause / Fortsetzen |
| `x` | Wiedergabe stoppen |
| `n` / `p` | nächster / vorheriger Titel der Liste |
| `r` | zufälliger Eintrag |
| `s` oder `/` | Radiosender suchen |
| `y` | YouTube durchsuchen |
| `o` | URL oder Playlist öffnen |
| `t` | Top-100-Sender weltweit laden |
| `1 2 3 4` / `Tab` | Reiter wechseln |
| `f` | Favorit an/aus |
| `d` | Favorit löschen bzw. Verlauf leeren |
| `D` | markierten YouTube-/Instagram-Titel als MP3 herunterladen (nach `~/Music/CLIRadio`) |
| `V` | markierten YouTube-/Instagram-Titel als Video herunterladen – öffnet eine Qualitätsauswahl (Beste, 1080p, 720p, 480p, 360p), Ergebnis landet in `~/Videos/CLIRadio` |
| `R` | laufendes Audio (Radio, YouTube, Datei) als MP3 mitschneiden – erneut drücken zum Stoppen, landet in `~/Music/CLIRadio` |
| `+` / `-` | Lautstärke (0 – 150 %) |
| `m` | stumm schalten |
| `v` | Visualizer-Modus wechseln |
| `?` / `h` | Hilfe |
| `q` | beenden |

## Wie es funktioniert

```
Radio-URL ─┐
           ├─► ffmpeg (Decoder) ──► PCM s16le 44,1 kHz stereo
yt-dlp  ───┘                              │
                                          ├─► FFT-Analyzer  ──► Visualizer
                                          └─► Lautstärke    ──► ffmpeg (Ausgabe)
                                                                  audiotoolbox /
                                                                  pulse / alsa
```

Ein erster ffmpeg-Prozess dekodiert die Quelle zu rohem PCM. Go liest dieses
PCM, analysiert es (FFT für das Spektrum, RMS für die Stereo-Pegel), wendet die
Lautstärke an und schiebt es an einen zweiten ffmpeg-Prozess, der die
Soundkarte bedient. Weil beide Prozesse dieselbe ffmpeg-Installation nutzen,
gibt es keine zusätzlichen Audio-Abhängigkeiten und kein cgo.

Pause funktioniert über den Rückstau der Pipe – auch der Decoder hält an.
Bricht ein Livestream ab, verbindet sich CLIRadio bis zu sechsmal mit
wachsender Wartezeit neu.

### Farbtiefe

CLIRadio erkennt anhand von `COLORTERM`/`TERM`, ob das Terminal 24-Bit-Farben
kann, und weicht sonst auf die 256-Farben-Palette aus. `NO_COLOR=1` schaltet
die Farben des Visualizers ab.

## Konfiguration

`~/.config/cliradio/config.json` (Pfad überschreibbar mit
`CLIRADIO_CONFIG_DIR`):

```json
{
  "volume": 0.8,
  "vis_mode": 0,
  "favorites": [ … ],
  "history": [ … ],
  "audio_out": "audiotoolbox"
}
```

Zusätzliche Umgebungsvariablen:

- `CLIRADIO_AUDIO_OUT` – Ausgabegerät erzwingen
  (`audiotoolbox`, `pulse`, `alsa`, `sdl`, `oss`, `null`)
- `NO_COLOR` – Farben aus

## Tests

```bash
go test ./...
```

Die Tests prüfen die FFT gegen bekannte Signale, spielen über den `null`-Sink
eine echte Datei durch die komplette ffmpeg-Kette und rendern alle
Visualizer-Modi in vielen Terminalgrößen.

Zum Anschauen einzelner Frames:

```bash
CLIRADIO_PREVIEW=1 go test ./internal/ui -run TestPreviewFrames
cat /tmp/frame-BALKEN.txt
```

## Aufbau

```
main.go                  CLI, Flags, Programmstart
internal/audio/fft.go    FFT, Bandaufteilung, Glättung, Peak-Caps, Wellenform
internal/audio/player.go ffmpeg-Prozesskette, ICY-Metadaten, Lautstärke, Pause
internal/sources/        Radio-Browser-API, yt-dlp, mitgelieferte Senderliste
internal/config/         Favoriten, Verlauf, Einstellungen
internal/core/           gemeinsamer Track-Typ
internal/ui/             Bubble-Tea-Modell, Visualizer, Layout, Farben
```

## Bekannte Grenzen

- macOS, Linux und Windows laufen. Unter Windows wird zusätzlich `ffplay`
  benötigt (liegt jeder ffmpeg-Distribution bei) – siehe Voraussetzungen.
- Bei Livestreams gibt es kein Spulen – `n`/`p` wechseln den Eintrag.
- Sehr exotische Streams (DRM, manche HLS-Varianten) kann ffmpeg nicht öffnen;
  die Fehlermeldung erscheint dann in der Fußzeile.
