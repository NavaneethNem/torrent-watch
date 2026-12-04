package ui

import (
	"context"

	"github.com/NavaneethNem/torrent-watch/interfaces"
	"github.com/NavaneethNem/torrent-watch/internal/stream"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

type Mode int

const (
	List Mode = iota
	ShowDescription
	ShowFiles
	Search
	PickVideo
)

type VideoSession interface {
	Videos() []stream.Video
	Play(context.Context, int, func(string)) error
}

type Config struct {
	Client         interfaces.Client
	Context        context.Context
	WithTorrent    func(context.Context, string, func(string), func(VideoSession) error) error
	Persist        bool
	DownloadFolder string
	Debug          bool
}

type Model struct {
	config      Config
	initial     tea.Cmd
	mode        Mode
	width       int
	height      int
	torrents    []interfaces.Torrent
	cursor      int
	listOffset  int
	detailStart int
	number      string
	searchInput textinput.Model
	query       string
	message     string
	showHelp    bool

	search      *request
	detail      *request
	player      *playback
	playing     string
	videos      []stream.Video
	videoCursor int
	videoOffset int
	videoCancel context.CancelFunc
}

type request struct {
	cancel context.CancelFunc
}

type searchResult struct {
	request  *request
	query    string
	torrents []interfaces.Torrent
	err      error
}

type detailResult struct {
	request     *request
	description string
	files       []interfaces.TorrentFile
	err         error
}

type actionResult struct {
	message string
	err     error
	quit    bool
}
