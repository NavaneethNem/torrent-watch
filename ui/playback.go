package ui

import (
	"context"
	"errors"

	"github.com/NavaneethNem/torrent-watch/interfaces"
	"github.com/NavaneethNem/torrent-watch/internal/stream"
	tea "github.com/charmbracelet/bubbletea"
)

type playback struct {
	ctx          context.Context
	cancel       context.CancelFunc
	resultCursor int
	events       chan tea.Msg
	done         chan error
	choices      chan videoChoice
}

type videoChoice struct {
	ctx   context.Context
	index int
}

type playerProgress struct {
	player  *playback
	ctx     context.Context
	message string
}

type playerDone struct {
	player *playback
	err    error
}

type videoChoices struct {
	player *playback
	videos []stream.Video
}

type videoDone struct {
	player *playback
	err    error
}

func (m *Model) beginPlayback(result interfaces.Torrent) tea.Cmd {
	if m.player != nil {
		return nil
	}
	if m.config.WithTorrent == nil || result.MagnetLink == "" {
		m.message = "Playback is unavailable for this result"
		return nil
	}

	m.showList()
	ctx, cancel := context.WithCancel(m.config.Context)
	player := &playback{
		ctx: ctx, cancel: cancel, resultCursor: m.cursor,
		events: make(chan tea.Msg, 1), done: make(chan error, 1),
		choices: make(chan videoChoice, 1),
	}
	m.player, m.playing, m.message = player, "Opening torrent…", ""
	withTorrent := m.config.WithTorrent
	return func() tea.Msg {
		go func() {
			player.done <- withTorrent(ctx, result.MagnetLink, player.report(ctx), player.useTorrent)
		}()
		return player.wait()()
	}
}

func (p *playback) useTorrent(session VideoSession) error {
	videos := session.Videos()
	switch len(videos) {
	case 0:
		return errors.New("this torrent has no supported video files")
	case 1:
		return session.Play(p.ctx, videos[0].Index, p.report(p.ctx))
	}

	p.send(videoChoices{p, videos})
	for {
		select {
		case <-p.ctx.Done():
			return p.ctx.Err()
		case choice := <-p.choices:
			err := session.Play(choice.ctx, choice.index, p.report(choice.ctx))
			if ctxErr := choice.ctx.Err(); ctxErr != nil {
				err = ctxErr
			}
			p.send(videoDone{p, err})
		}
	}
}

func (p *playback) report(ctx context.Context) func(string) {
	return func(message string) {
		p.send(playerProgress{p, ctx, message})
	}
}

func (p *playback) send(msg tea.Msg) {
	select {
	case p.events <- msg:
	case <-p.ctx.Done():
	}
}

func (p *playback) wait() tea.Cmd {
	return func() tea.Msg {
		select {
		case err := <-p.done:
			return playerDone{p, err}
		default:
		}
		select {
		case err := <-p.done:
			return playerDone{p, err}
		case msg := <-p.events:
			return msg
		}
	}
}

func (m *Model) updatePlayback(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case playerProgress:
		if msg.player == m.player {
			if msg.ctx.Err() == nil {
				m.playing = msg.message
			}
			return m.player.wait()
		}
	case videoChoices:
		if msg.player == m.player {
			if m.player.ctx.Err() == nil {
				m.cancelDetail()
				m.mode, m.videos = PickVideo, msg.videos
				m.cursor = m.player.resultCursor
				m.videoCursor, m.videoOffset = 0, 0
				m.playing, m.message = "", ""
			}
			return m.player.wait()
		}
	case videoDone:
		if msg.player == m.player {
			m.videoCancel()
			m.videoCancel, m.playing = nil, ""
			m.message = playbackMessage(msg.err)
			return m.player.wait()
		}
	case playerDone:
		if msg.player == m.player {
			err := msg.err
			if ctxErr := m.player.ctx.Err(); ctxErr != nil {
				err = ctxErr
			}
			m.player.cancel()
			m.player, m.playing = nil, ""
			if m.mode == PickVideo {
				m.showList()
			}
			m.message = playbackMessage(err)
			if len(m.videos) > 0 && errors.Is(err, context.Canceled) {
				m.message = ""
			}
			m.videos, m.videoCancel = nil, nil
		}
	}
	return nil
}

func (m *Model) playSelectedVideo() {
	if m.videoCancel != nil {
		return
	}
	ctx, cancel := context.WithCancel(m.player.ctx)
	m.videoCancel = cancel
	m.playing, m.message = "Starting playback…", ""
	m.player.choices <- videoChoice{ctx, m.videos[m.videoCursor].Index}
}

func (m *Model) stopVideo() {
	if m.videoCancel != nil {
		m.videoCancel()
		m.playing = "Stopping playback…"
		return
	}
	m.player.cancel()
	m.showList()
	m.playing, m.message = "Closing torrent…", ""
}

func playbackMessage(err error) string {
	switch {
	case errors.Is(err, context.Canceled):
		return "Playback cancelled"
	case err != nil:
		return "Playback failed: " + err.Error()
	default:
		return "Playback ended"
	}
}
