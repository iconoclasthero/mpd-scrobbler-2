package client

import "time"

type Song struct {
	Artist      string
	Album       string
	AlbumArtist string
	Title       string
	Start       time.Time

	RecordingMBID    string
	TrackMBID        string
	ReleaseMBID      string
	ReleaseGroupMBID string
	ArtistMBID       string
}

func (s Song) String() string {
	return s.Title + " by " + s.Artist
}
