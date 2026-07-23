// Package listenbrainz is a small client for the ListenBrainz "submit
// listens" API.
//
// See https://listenbrainz.readthedocs.io/en/latest/users/api/core.html and
// https://listenbrainz.readthedocs.io/en/latest/users/json.html for details
// of the API this wraps.
package listenbrainz

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// UriApiBase is the default, official ListenBrainz submit-listens endpoint.
const UriApiBase = "https://api.listenbrainz.org/1/submit-listens"

// listenType values, see the JSON documentation linked above.
const (
	listenTypeSingle     = "single"
	listenTypePlayingNow = "playing_now"
)

// Api is a client for the ListenBrainz submit-listens endpoint.
type Api struct {
	uri    string
	token  string
	client *http.Client
}

// New creates an Api using the given user token (found on
// https://listenbrainz.org/settings/). If uri is empty the official
// ListenBrainz API is used, this can be overridden to point at a
// self-hosted, or otherwise compatible, server.
func New(token, uri string) *Api {
	if uri == "" {
		uri = UriApiBase
	}

	return &Api{uri: uri, token: token, client: http.DefaultClient}
}

// AdditionalInfo holds the optional additional_info fields understood by
// ListenBrainz. Fields left as their zero value are omitted from the
// request.
type AdditionalInfo struct {
	ReleaseGroupMBID  string   `json:"release_group_mbid,omitempty"`
	ReleaseMBID       string   `json:"release_mbid,omitempty"`
	RecordingMBID     string   `json:"recording_mbid,omitempty"`
	TrackMBID         string   `json:"track_mbid,omitempty"`
	ArtistMBIDs       []string `json:"artist_mbids,omitempty"`
	WorkMBIDs         []string `json:"work_mbids,omitempty"`
	Tracknumber       string   `json:"tracknumber,omitempty"`
	ISRC              string   `json:"isrc,omitempty"`
	SpotifyID         string   `json:"spotify_id,omitempty"`
	Tags              []string `json:"tags,omitempty"`
	MediaPlayer       string   `json:"media_player,omitempty"`
	MediaPlayerVer    string   `json:"media_player_version,omitempty"`
	SubmissionClient  string   `json:"submission_client,omitempty"`
	SubmissionClientV string   `json:"submission_client_version,omitempty"`
	MusicService      string   `json:"music_service,omitempty"`
	MusicServiceName  string   `json:"music_service_name,omitempty"`
	OriginUrl         string   `json:"origin_url,omitempty"`
	DurationMs        int64    `json:"duration_ms,omitempty"`
	Label             string   `json:"label,omitempty"`
}

// TrackMetadata is the minimal set of information needed to describe a
// listen. ArtistName and TrackName are required.
type TrackMetadata struct {
	ArtistName     string          `json:"artist_name"`
	TrackName      string          `json:"track_name"`
	ReleaseName    string          `json:"release_name,omitempty"`
	AdditionalInfo *AdditionalInfo `json:"additional_info,omitempty"`
}

// Listen is a single payload entry: either a completed listen (with
// ListenedAt set) or a playing_now notification (ListenedAt omitted).
type Listen struct {
	ListenedAt    int64         `json:"listened_at,omitempty"`
	TrackMetadata TrackMetadata `json:"track_metadata"`
}

type submission struct {
	ListenType string   `json:"listen_type"`
	Payload    []Listen `json:"payload"`
}

// apiError mirrors the error body ListenBrainz returns, e.g.
//
//	{"code": 400, "error": "..."}
type apiError struct {
	Code    int    `json:"code"`
	Message string `json:"error"`
}

// Err is returned when the ListenBrainz API responds with an error.
type Err struct {
	Code    int
	Message string
}

func (e *Err) Error() string {
	return fmt.Sprintf("listenbrainz[%d]: %s", e.Code, e.Message)
}

func (api *Api) submit(listenType string, listens []Listen) error {
	body, err := json.Marshal(submission{ListenType: listenType, Payload: listens})
	if err != nil {
		return err
	}

	req, err := http.NewRequest(http.MethodPost, api.uri, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Token "+api.token)
	req.Header.Set("Content-Type", "application/json")

	res, err := api.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()

	if res.StatusCode == http.StatusOK {
		return nil
	}

	var apiErr apiError
	if err := json.NewDecoder(res.Body).Decode(&apiErr); err != nil {
		return &Err{Code: res.StatusCode, Message: "unknown error"}
	}

	return &Err{Code: apiErr.Code, Message: apiErr.Message}
}

// Scrobble submits a single completed listen with the given timestamp.
func (api *Api) Scrobble(track TrackMetadata, timestamp time.Time) error {
	return api.submit(listenTypeSingle, []Listen{{
		ListenedAt:    timestamp.Unix(),
		TrackMetadata: track,
	}})
}

// UpdateNowPlaying submits a playing_now notification. Per the API, no
// timestamp should be included in this type of submission.
func (api *Api) UpdateNowPlaying(track TrackMetadata) error {
	return api.submit(listenTypePlayingNow, []Listen{{
		TrackMetadata: track,
	}})
}
