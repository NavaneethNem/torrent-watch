package interfaces

import "context"

type Client interface {
	Search(ctx context.Context, query string) ([]Torrent, error)
	NavigateTo(torrent Torrent) error
	FetchTorrentDescription(ctx context.Context, torrent Torrent) (string, error)
	FetchTorrentFiles(ctx context.Context, torrent Torrent) ([]TorrentFile, error)
}
