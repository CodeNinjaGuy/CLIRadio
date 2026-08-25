package sources

import "github.com/martinbundschuh/cliradio/internal/core"

func st(name, url, genre, country string, br int) core.Track {
	return core.Track{Kind: core.KindRadio, Name: name, URL: url, Genre: genre, Country: country, Bitrate: br}
}

// DefaultStations ist die mitgelieferte Senderliste (offline verfügbar).
func DefaultStations() []core.Track {
	return []core.Track{
		// --- Deutschland
		st("Deutschlandfunk", "https://st01.sslstream.dlf.de/dlf/01/128/mp3/stream.mp3", "news, talk", "Deutschland", 128),
		st("Deutschlandfunk Kultur", "https://st02.sslstream.dlf.de/dlf/02/128/mp3/stream.mp3", "kultur, talk", "Deutschland", 128),
		st("Deutschlandfunk Nova", "https://st03.sslstream.dlf.de/dlf/03/128/mp3/stream.mp3", "pop, wissen", "Deutschland", 128),
		st("1LIVE", "https://wdr-1live-live.icecastssl.wdr.de/wdr/1live/live/mp3/128/stream.mp3", "pop, charts", "Deutschland", 128),
		st("WDR 2", "https://wdr-wdr2-rheinland.icecastssl.wdr.de/wdr/wdr2/rheinland/mp3/128/stream.mp3", "pop, news", "Deutschland", 128),
		st("SWR3", "https://liveradio.swr.de/sw282p3/swr3/play.mp3", "pop, rock", "Deutschland", 128),
		st("N-JOY", "https://icecast.ndr.de/ndr/njoy/live/mp3/128/stream.mp3", "pop, charts", "Deutschland", 128),
		st("Fritz", "https://dispatcher.rndfnk.com/rbb/fritz/live/mp3/mid", "alternative, indie", "Deutschland", 128),
		st("egoFM", "https://mp3.egofm.c.nmdn.net/ps-egofm_192/livestream.mp3", "indie, alternative", "Deutschland", 192),
		st("ByteFM", "https://byte.ipercast.net/bytefm128.mp3", "indie, elektro", "Deutschland", 128),
		st("Rock Antenne", "https://stream.rockantenne.de/rockantenne/stream/mp3", "rock, classic rock", "Deutschland", 128),
		st("Radio BOB!", "https://streams.radiobob.de/bob-national/mp3-192/streams.radiobob.de/", "rock", "Deutschland", 192),
		st("sunshine live", "https://stream.sunshine-live.de/live/mp3-192", "electronic, dance", "Deutschland", 192),
		st("Klassik Radio", "https://stream.klassikradio.de/live/mp3-192/stream.klassikradio.de/", "klassik", "Deutschland", 192),
		st("80s80s", "https://regiocast.streamabc.net/regc-80s80s2367-mp3-192-4409824", "80s, pop", "Deutschland", 192),

		// --- Österreich / Schweiz
		st("FM4", "https://orf-live.ors-shoutcast.at/fm4-q2a", "alternative, indie", "Österreich", 192),
		st("Radio Swiss Jazz", "https://stream.srg-ssr.ch/m/rsj/mp3_128", "jazz", "Schweiz", 128),
		st("Radio Swiss Classic", "https://stream.srg-ssr.ch/m/rsc_de/mp3_128", "klassik", "Schweiz", 128),

		// --- SomaFM
		st("SomaFM · Groove Salad", "https://ice1.somafm.com/groovesalad-256-mp3", "downtempo, ambient", "USA", 256),
		st("SomaFM · Drone Zone", "https://ice1.somafm.com/dronezone-256-mp3", "ambient, drone", "USA", 256),
		st("SomaFM · Lush", "https://ice1.somafm.com/lush-128-mp3", "vocal, chillout", "USA", 128),
		st("SomaFM · Indie Pop Rocks", "https://ice1.somafm.com/indiepop-128-mp3", "indie, pop", "USA", 128),
		st("SomaFM · Secret Agent", "https://ice1.somafm.com/secretagent-128-mp3", "lounge, spy jazz", "USA", 128),
		st("SomaFM · DEF CON Radio", "https://ice1.somafm.com/defcon-256-mp3", "electronic, hacker", "USA", 256),
		st("SomaFM · Fluid", "https://ice1.somafm.com/fluid-128-mp3", "instrumental hip hop, lofi", "USA", 128),
		st("SomaFM · Deep Space One", "https://ice1.somafm.com/deepspaceone-128-mp3", "space, ambient", "USA", 128),

		// --- International
		st("Radio Paradise · Main Mix", "https://stream.radioparadise.com/mp3-192", "eclectic, rock", "USA", 192),
		st("Radio Paradise · Mellow", "https://stream.radioparadise.com/mellow-192", "mellow, acoustic", "USA", 192),
		st("Radio Paradise · Rock", "https://stream.radioparadise.com/rock-192", "rock", "USA", 192),
		st("KEXP 90.3 Seattle", "https://kexp-mp3-128.streamguys1.com/kexp128.mp3", "indie, alternative", "USA", 128),
		st("NTS Radio 1", "https://stream-relay-geo.ntslive.net/stream", "eclectic, electronic", "UK", 128),
		st("NTS Radio 2", "https://stream-relay-geo.ntslive.net/stream2", "eclectic, electronic", "UK", 128),
		st("FIP", "https://icecast.radiofrance.fr/fip-midfi.mp3", "eclectic", "Frankreich", 128),
		st("FIP Rock", "https://icecast.radiofrance.fr/fiprock-midfi.mp3", "rock", "Frankreich", 128),
		st("FIP Jazz", "https://icecast.radiofrance.fr/fipjazz-midfi.mp3", "jazz", "Frankreich", 128),
		st("France Inter", "https://icecast.radiofrance.fr/franceinter-midfi.mp3", "talk, kultur", "Frankreich", 128),
		st("Jazz24", "https://live.amperwave.net/direct/ppm-jazz24aac256-ibc1", "jazz", "USA", 256),
		st("Nightride FM", "https://stream.nightride.fm/nightride.m4a", "synthwave, retrowave", "International", 128),
		st("BBC Radio 6 Music", "http://as-hls-ww-live.akamaized.net/pool_904/live/ww/bbc_6music/bbc_6music.isml/bbc_6music-audio%3d96000.norewind.m3u8", "alternative, indie", "UK", 96),
		st("BBC Radio 1", "http://as-hls-ww-live.akamaized.net/pool_904/live/ww/bbc_radio_one/bbc_radio_one.isml/bbc_radio_one-audio%3d96000.norewind.m3u8", "pop, charts", "UK", 96),
	}
}

// GenreTags sind Vorschläge für die Genre-Schnellsuche.
var GenreTags = []string{
	"rock", "pop", "jazz", "classical", "electronic", "techno", "house",
	"hip hop", "lofi", "ambient", "metal", "reggae", "blues", "soul",
	"funk", "indie", "punk", "country", "news", "chillout", "80s", "90s",
}
