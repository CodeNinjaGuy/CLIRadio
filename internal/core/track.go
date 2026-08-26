package core

import "strings"

// Kind beschreibt die Herkunft eines abspielbaren Eintrags.
type Kind string

const (
	KindRadio     Kind = "radio"
	KindYouTube   Kind = "youtube"
	KindInstagram Kind = "instagram"
	KindFile      Kind = "file"
)

// Track ist ein abspielbarer Eintrag (Radiosender, YouTube-Video, Datei).
type Track struct {
	Kind Kind   `json:"kind"`
	Name string `json:"name"`
	// URL ist bei Radio die Stream-URL, bei YouTube die Watch-URL.
	URL      string `json:"url"`
	Genre    string `json:"genre,omitempty"`
	Country  string `json:"country,omitempty"`
	Bitrate  int    `json:"bitrate,omitempty"`
	Codec    string `json:"codec,omitempty"`
	Uploader string `json:"uploader,omitempty"`
	Duration int    `json:"duration,omitempty"` // Sekunden, 0 = live
	Votes    int    `json:"votes,omitempty"`
}

// Live meldet, ob es sich um einen endlosen Livestream handelt.
func (t Track) Live() bool { return t.Duration <= 0 }

// Subtitle liefert eine kompakte Zusatzzeile für Listen.
func (t Track) Subtitle() string {
	parts := []string{}
	switch t.Kind {
	case KindYouTube, KindInstagram:
		if t.Uploader != "" {
			parts = append(parts, t.Uploader)
		}
		if t.Duration > 0 {
			parts = append(parts, FormatDuration(t.Duration))
		}
	default:
		if t.Country != "" {
			parts = append(parts, t.Country)
		}
		if t.Genre != "" {
			g := t.Genre
			if len(g) > 34 {
				g = g[:34] + "…"
			}
			parts = append(parts, g)
		}
		if t.Bitrate > 0 {
			parts = append(parts, itoa(t.Bitrate)+" kbps")
		}
	}
	return strings.Join(parts, " · ")
}

// Badge liefert ein kurzes Herkunfts-Label.
func (t Track) Badge() string {
	switch t.Kind {
	case KindYouTube:
		return "YT"
	case KindInstagram:
		return "IG"
	case KindFile:
		return "FILE"
	default:
		return "FM"
	}
}

// Downloadable meldet, ob der Track über yt-dlp heruntergeladen werden kann
// (MP3 mit D, Video mit V).
func (t Track) Downloadable() bool {
	return t.Kind == KindYouTube || t.Kind == KindInstagram
}

// Same vergleicht zwei Tracks anhand der URL.
func (t Track) Same(o Track) bool { return t.URL != "" && t.URL == o.URL }

// FormatDuration formatiert Sekunden als m:ss bzw. h:mm:ss.
func FormatDuration(sec int) string {
	if sec <= 0 {
		return "LIVE"
	}
	h := sec / 3600
	m := (sec % 3600) / 60
	s := sec % 60
	if h > 0 {
		return itoa(h) + ":" + pad2(m) + ":" + pad2(s)
	}
	return itoa(m) + ":" + pad2(s)
}

func pad2(v int) string {
	if v < 10 {
		return "0" + itoa(v)
	}
	return itoa(v)
}

func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
