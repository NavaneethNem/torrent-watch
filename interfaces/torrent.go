package interfaces

import (
	"context"
	"errors"

	"github.com/inhies/go-bytesize"
)

type Torrent struct {
	Client      Client
	ID          string
	Title       string
	Description string
	InfoHash    string
	Files       []TorrentFile
	MagnetLink  string
	Size        int
	Uploaded    string
	Seeders     int
	Leechers    int
}

func (t Torrent) GetPrettySize() string {
	return bytesize.New(float64(t.Size)).String()
}

func (t Torrent) FetchDescription(ctx context.Context) (string, error) {
	if t.Client == nil {
		return "", errors.New("torrent has no client")
	}
	return t.Client.FetchTorrentDescription(ctx, t)
}

func (t Torrent) FetchFiles(ctx context.Context) ([]TorrentFile, error) {
	if t.Client == nil {
		return nil, errors.New("torrent has no client")
	}
	return t.Client.FetchTorrentFiles(ctx, t)
}
