package scrobble

import (
	"encoding/json"
	"fmt"
	"log"
	"strings"

	"github.com/iconoclasthero/mpd-scrobbler-2/scrobble/lastfm"
	"github.com/iconoclasthero/mpd-scrobbler-2/scrobble/listenbrainz"
)

type Scrobbler interface {
	Scrobble(Track) error
	NowPlaying(Track) error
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
func New(db Database, name string, conf map[string]string, verbose bool) (Scrobbler, error) {
	queue, err := db.Queue([]byte(name))
	if err != nil {
		return nil, err
	}

	scrobbler, err := newScrobbler(name, conf, verbose)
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

		err = scrobbler.Scrobble(track)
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

func newScrobbler(name string, conf map[string]string, verbose bool) (Scrobbler, error) {
	switch conf["type"] {
	case "listenbrainz":
		if conf["token"] == "" {
			return nil, fmt.Errorf("listenbrainz: missing token")
		}

		api := listenbrainz.New(conf["token"], conf["uri"])
		return &listenbrainzScrobbler{api, name, verbose}, nil

	case "lastfm", "":
		api := lastfm.New(conf["key"], conf["secret"], conf["uri"])
		return &lastfmScrobbler{api, conf["username"], conf["password"], false, name, verbose}, nil

	default:
		return nil, fmt.Errorf("unknown scrobbler type %q", conf["type"])
	}
}

type queuedScrobbler struct {
	Scrobbler
	queue Queue
}

func (api *queuedScrobbler) Scrobble(track Track) (err error) {
	for err == nil {
		err = api.Scrobbler.Scrobble(track)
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
			log.Printf("[%s] Queued: %s by %s\n", api.Name(), track.Title, track.Artist)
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
	verbose  bool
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

// Note: Last.fm's optional "mbid" scrobble parameter isn't wired up here.
// It's documented as a track-level MusicBrainz id, but per the same legacy
// naming ambiguity described on Track (and confirmed by MusicBrainz/Picard's
// own tag mapping), the field that actually corresponds to it is unclear
// enough to leave alone rather than guess. Last.fm scrobbling works fine
// without it.
func (api *lastfmScrobbler) Scrobble(track Track) error {
	if err := api.login(); err != nil {
		return err
	}

	args := lastfm.ScrobbleArgs{
		Artist:      track.Artist,
		Album:       track.Album,
		AlbumArtist: track.AlbumArtist,
		Track:       track.Title,
		Timestamp:   track.Timestamp.Unix(),
	}

	if api.verbose {
		log.Printf("[%s] -> track.scrobble: %+v\n", api.Name(), args)
	}

	err := api.api.Scrobble(args)

	if err == nil {
		log.Printf("[%s] Submitted: %s by %s\n", api.Name(), track.Title, track.Artist)
	}

	return err
}

func (api *lastfmScrobbler) NowPlaying(track Track) error {
	if err := api.login(); err != nil {
		return err
	}

	args := lastfm.UpdateNowPlayingArgs{
		Artist:      track.Artist,
		Track:       track.Title,
		Album:       track.Album,
		AlbumArtist: track.AlbumArtist,
	}

	if api.verbose {
		log.Printf("[%s] -> track.updateNowPlaying: %+v\n", api.Name(), args)
	}

	err := api.api.UpdateNowPlaying(args)

	if err == nil {
		log.Printf("[%s] NowPlaying: %s by %s\n", api.Name(), track.Title, track.Artist)
	}

	return err
}

// listenbrainzScrobbler adapts the listenbrainz.Api client to the Scrobbler
// interface. Note ListenBrainz's track_metadata has no dedicated
// album-artist field (nor a corresponding album-artist MBID field), so that
// metadata is accepted on Track but not submitted.
type listenbrainzScrobbler struct {
	api     *listenbrainz.Api
	name    string
	verbose bool
}

func (api *listenbrainzScrobbler) Name() string {
	return api.name
}

func (api *listenbrainzScrobbler) Scrobble(track Track) error {
	tm := trackMetadata(track)

	if api.verbose {
		logListen(api.Name(), "submit_listens (single)", listenbrainz.Listen{
			ListenedAt:    track.Timestamp.Unix(),
			TrackMetadata: tm,
		})
	}

	err := api.api.Scrobble(tm, track.Timestamp)

	if err == nil {
		log.Printf("[%s] Submitted: %s by %s\n", api.Name(), track.Title, track.Artist)
	}

	return err
}

func (api *listenbrainzScrobbler) NowPlaying(track Track) error {
	tm := trackMetadata(track)

	if api.verbose {
		logListen(api.Name(), "submit_listens (playing_now)", listenbrainz.Listen{
			TrackMetadata: tm,
		})
	}

	err := api.api.UpdateNowPlaying(tm)

	if err == nil {
		log.Printf("[%s] NowPlaying: %s by %s\n", api.Name(), track.Title, track.Artist)
	}

	return err
}

// logListen prints the exact JSON body (minus the listen_type/payload
// wrapper) that will be sent for a listen. The auth token is never part of
// this body — it's only ever sent as the Authorization header — so this is
// safe to log in full.
func logListen(name, what string, listen listenbrainz.Listen) {
//	body, err := json.Marshal(listen)
	body, err := json.MarshalIndent(listen, "", "  ")
	if err != nil {
		log.Printf("[%s] -> %s: (failed to marshal for logging: %s)\n", name, what, err)
		return
	}

	log.Printf("[%s] -> %s: \n%s\n", name, what, body)

//  blockBody := strings.ReplaceAll(string(body), "\n", "\n│ ")
//  log.Printf("[%s] -> %s: \n│ %s\n", name, what, blockBody)
}

//func logListen(name, what string, listen listenbrainz.Listen) {
//    body, err := json.MarshalIndent(listen, "", "  ")
//    if err != nil {
//        log.Printf("[%s] -> %s: (failed to marshal for logging: %s)",
//            name, what, err)
//        return
//    }
//
//    lines := strings.Split(string(body), "\n")
//
//    if len(lines) > 0 {
//        lines[0] = "┌ " + lines[0]
//        for i := 1; i < len(lines)-1; i++ {
//            lines[i] = "│ " + lines[i]
//        }
//        if len(lines) > 1 {
//            lines[len(lines)-1] = "└ " + lines[len(lines)-1]
//        }
//    }
//
//    log.Printf("[%s] -> %s:\n%s", name, what, strings.Join(lines, "\n"))
//}

// splitMBIDs splits a raw MPD multi-value MBID tag on ';'. MPD joins
// multi-artist tags into one value rather than repeating the tag line, and
// the separator may or may not have a trailing space (e.g. "id1;id2" or
// "id1; id2") depending on what tagged the file. Since an MBID (a UUID)
// can never itself contain a ';', splitting on it unconditionally and
// trimming each piece is always safe.
//func splitMBIDs(raw string) []string {
//	var ids []string
//	for _, part := range strings.Split(raw, ";") {
//		part = strings.TrimSpace(part)
//		if part != "" {
//			ids = append(ids, part)
//		}
//	}
//	return ids
//}
func splitMBIDs(raw string) []string {
	var ids []string
	for _, part := range strings.FieldsFunc(raw, func(r rune) bool {
		return r == ';' || r == '/' || r == ','
	}) {
		part = strings.TrimSpace(part)
		if part != "" {
			ids = append(ids, part)
		}
	}
	return ids
}

// trackMetadata maps a Track onto ListenBrainz's schema. See the field
// comments on Track for what each MusicBrainz id actually represents.
func trackMetadata(track Track) listenbrainz.TrackMetadata {
	info := listenbrainz.AdditionalInfo{
		RecordingMBID:    track.RecordingMBID,
		TrackMBID:        track.TrackMBID,
		ReleaseMBID:      track.ReleaseMBID,
		ReleaseGroupMBID: track.ReleaseGroupMBID,
	}
	if track.ArtistMBID != "" {
		info.ArtistMBIDs = splitMBIDs(track.ArtistMBID)
	}

	tm := listenbrainz.TrackMetadata{
		ArtistName:  track.Artist,
		TrackName:   track.Title,
		ReleaseName: track.Album,
	}

	hasMBID := track.RecordingMBID != "" || track.TrackMBID != "" ||
		track.ReleaseMBID != "" || track.ReleaseGroupMBID != "" || track.ArtistMBID != ""
	if hasMBID {
		tm.AdditionalInfo = &info
	}

	return tm
}
