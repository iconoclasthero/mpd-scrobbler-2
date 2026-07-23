package scrobble

import (
	"fmt"
	"log"
	"time"

	"github.com/iconoclasthero/mpd-scrobbler-2/scrobble/lastfm"
	"github.com/iconoclasthero/mpd-scrobbler-2/scrobble/listenbrainz"
)

type Scrobbler interface {
	Scrobble(artist, album, albumArtist, title string, timestamp time.Time) error
	NowPlaying(artist, album, albumArtist, title string) error
	Name() string
}

// New builds a Scrobbler for the section of config named name. conf is the
// map of keys read from that section of the config file. Which keys are
// used depends on conf["type"]:
//
//	type = "lastfm" (the default, for backwards compatibility)
//	  key      - api key
//	  secret   - api secret
//	  username
//	  password
//	  uri      - optional, api endpoint, allows lastfm-compatible services
//
//	type = "listenbrainz"
//	  token - user token, from https://listenbrainz.org/settings/
//	  uri   - optional, submit-listens endpoint, allows self-hosted or
//	          compatible servers
func New(db Database, name string, conf map[string]string) (Scrobbler, error) {
	queue, err := db.Queue([]byte(name))
	if err != nil {
		return nil, err
	}

	scrobbler, err := newScrobbler(name, conf)
	if err != nil {
		return nil, err
	}

	log.Printf("[%s] Emptying queue\n", name)
	for {
		track, err := queue.Dequeue()
		if err != nil {
			if err != QUEUE_EMPTY {
				queue.Enqueue(track)
				log.Printf("[%s] Queued: %s by %s\n", name, track.Title, track.Artist)
			}
			log.Printf("[%s] %s\n", name, err)
			break
		}

		err = scrobbler.Scrobble(track.Artist, track.Album, track.AlbumArtist, track.Title, track.Timestamp)
		if err != nil {
			queue.Enqueue(track)
			log.Printf("[%s] Queued: %s by %s\n", name, track.Title, track.Artist)
			log.Printf("[%s] %s\n", name, err)
			break
		}
	}

	log.Printf("[%s] Emptying done\n", name)

	return &queuedScrobbler{scrobbler, queue}, nil
}

func newScrobbler(name string, conf map[string]string) (Scrobbler, error) {
	switch conf["type"] {
	case "listenbrainz":
		if conf["token"] == "" {
			return nil, fmt.Errorf("listenbrainz: missing token")
		}

		api := listenbrainz.New(conf["token"], conf["uri"])
		return &listenbrainzScrobbler{api, name}, nil

	case "lastfm", "":
		api := lastfm.New(conf["key"], conf["secret"], conf["uri"])
		return &lastfmScrobbler{api, conf["username"], conf["password"], false, name}, nil

	default:
		return nil, fmt.Errorf("unknown scrobbler type %q", conf["type"])
	}
}

type queuedScrobbler struct {
	Scrobbler
	queue Queue
}

func (api *queuedScrobbler) Scrobble(artist, album, albumArtist, title string, timestamp time.Time) (err error) {
	track, err := Track{artist, album, albumArtist, title, timestamp}, nil
	for err == nil {
		err = api.Scrobbler.Scrobble(track.Artist, track.Album, track.AlbumArtist, track.Title, track.Timestamp)
		if err != nil {
			break
		}
		track, err = api.queue.Dequeue()
	}

	if err != nil {
		if err == QUEUE_EMPTY {
			return nil
		} else {
			api.queue.Enqueue(track)
			log.Printf("[%s] Queued: %s by %s\n", api.Name(), title, artist)
		}
	}

	return err
}

type lastfmScrobbler struct {
	api      *lastfm.Api
	username string
	password string
	loggedIn bool
	name     string
}

func (api *lastfmScrobbler) Name() string {
	return api.name
}

func (api *lastfmScrobbler) login() error {
	if !api.loggedIn {
		err := api.api.Login(api.username, api.password)
		if err == nil {
			log.Printf("[%s] Connected", api.Name())
			api.loggedIn = true
		}
		return err
	}
	return nil
}

func (api *lastfmScrobbler) Scrobble(artist, album, albumArtist, title string, timestamp time.Time) error {
	if err := api.login(); err != nil {
		return err
	}

	err := api.api.Scrobble(lastfm.ScrobbleArgs{
		Artist:      artist,
		Album:       album,
		AlbumArtist: albumArtist,
		Track:       title,
		Timestamp:   timestamp.Unix(),
	})

	if err == nil {
		log.Printf("[%s] Submitted: %s by %s\n", api.Name(), title, artist)
	}

	return err
}

func (api *lastfmScrobbler) NowPlaying(artist, album, albumArtist, title string) error {
	if err := api.login(); err != nil {
		return err
	}

	err := api.api.UpdateNowPlaying(lastfm.UpdateNowPlayingArgs{
		Artist:      artist,
		Track:       title,
		Album:       album,
		AlbumArtist: albumArtist,
	})

	if err == nil {
		log.Printf("[%s] NowPlaying: %s by %s\n", api.Name(), title, artist)
	}

	return err
}

// listenbrainzScrobbler adapts the listenbrainz.Api client to the Scrobbler
// interface. Note ListenBrainz's track_metadata has no dedicated
// album-artist field, so albumArtist is accepted (to satisfy the interface)
// but is not submitted.
type listenbrainzScrobbler struct {
	api  *listenbrainz.Api
	name string
}

func (api *listenbrainzScrobbler) Name() string {
	return api.name
}

func (api *listenbrainzScrobbler) Scrobble(artist, album, albumArtist, title string, timestamp time.Time) error {
	err := api.api.Scrobble(listenbrainz.TrackMetadata{
		ArtistName:  artist,
		TrackName:   title,
		ReleaseName: album,
	}, timestamp)

	if err == nil {
		log.Printf("[%s] Submitted: %s by %s\n", api.Name(), title, artist)
	}

	return err
}

func (api *listenbrainzScrobbler) NowPlaying(artist, album, albumArtist, title string) error {
	err := api.api.UpdateNowPlaying(listenbrainz.TrackMetadata{
		ArtistName:  artist,
		TrackName:   title,
		ReleaseName: album,
	})

	if err == nil {
		log.Printf("[%s] NowPlaying: %s by %s\n", api.Name(), title, artist)
	}

	return err
}
