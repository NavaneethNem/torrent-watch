package ui

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/NavaneethNem/torrent-watch/interfaces"
	"github.com/NavaneethNem/torrent-watch/internal/stream"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type testVideoSession struct {
	videos []stream.Video
	play   func(context.Context, int, func(string)) error
}

func (s testVideoSession) Videos() []stream.Video { return s.videos }

func (s testVideoSession) Play(ctx context.Context, index int, report func(string)) error {
	return s.play(ctx, index, report)
}

type searchClient struct {
	interfaces.Client
	started chan string
}

func (c searchClient) Search(ctx context.Context, query string) ([]interfaces.Torrent, error) {
	c.started <- query
	<-ctx.Done()
	return nil, ctx.Err()
}

func applyMessage(t *testing.T, m *Model, msg tea.Msg) tea.Cmd {
	t.Helper()
	next, cmd := m.Update(msg)
	*m = next.(Model)
	return cmd
}

func awaitMessage(t *testing.T, cmd tea.Cmd) tea.Msg {
	t.Helper()
	if cmd == nil {
		t.Fatal("expected command")
	}
	result := make(chan tea.Msg, 1)
	go func() { result <- cmd() }()
	select {
	case msg := <-result:
		return msg
	case <-time.After(time.Second):
		t.Fatal("command did not finish")
		return nil
	}
}

func TestSearchCancellationIgnoresLateResults(t *testing.T) {
	client := searchClient{started: make(chan string, 1)}
	m := InitialModel("", Config{Client: client})
	m.searchInput.SetValue("test query")
	cmd := applyMessage(t, &m, tea.KeyMsg{Type: tea.KeyEnter})
	result := make(chan tea.Msg, 1)
	go func() { result <- cmd() }()
	select {
	case query := <-client.started:
		if query != "test query" {
			t.Fatalf("searched for %q", query)
		}
	case <-time.After(time.Second):
		t.Fatal("search did not start")
	}
	applyMessage(t, &m, tea.KeyMsg{Type: tea.KeyEsc})
	select {
	case msg := <-result:
		applyMessage(t, &m, msg)
	case <-time.After(time.Second):
		t.Fatal("search did not cancel")
	}
	if m.mode != List || m.search != nil || m.message != "" {
		t.Fatal("cancelled search changed the results screen")
	}
}

func TestMousePlaybackAfterScrollAndResize(t *testing.T) {
	m := InitialModel("", Config{WithTorrent: func(ctx context.Context, magnet string, _ func(string), use func(VideoSession) error) error {
		if magnet != "magnet:?target" {
			return errors.New("unexpected magnet: " + magnet)
		}
		return use(testVideoSession{
			videos: []stream.Video{{Index: 7}},
			play: func(ctx context.Context, index int, report func(string)) error {
				if index != 7 {
					return errors.New("wrong file selected")
				}
				report("buffering")
				<-ctx.Done()
				return ctx.Err()
			},
		})
	}})
	m.mode = List
	m.torrents = make([]interfaces.Torrent, 12)
	for i := range m.torrents {
		m.torrents[i].Title = "Long \x1b[31m title\nwith\tcontrols\x1b[0m and wide 界 characters"
	}
	m.torrents[4].MagnetLink = "magnet:?target"

	applyMessage(t, &m, tea.WindowSizeMsg{Width: 40, Height: 9})
	applyMessage(t, &m, tea.MouseMsg{Button: tea.MouseButtonWheelDown})
	applyMessage(t, &m, tea.WindowSizeMsg{Width: 36, Height: 8})
	lines := strings.Split(m.View(), "\n")
	if len(lines) != 8 {
		t.Fatalf("window has %d lines, expected 8", len(lines))
	}
	for _, line := range lines {
		if strings.Contains(line, "\x1b[31m") || strings.ContainsRune(line, '\t') || lipgloss.Width(line) > 36 {
			t.Fatalf("unsafe or oversized row: %q", line)
		}
	}
	click := tea.MouseMsg{Button: tea.MouseButtonLeft, X: 4, Y: 2}
	drag := click
	drag.Action = tea.MouseActionMotion
	if cmd := applyMessage(t, &m, drag); cmd != nil {
		t.Fatal("mouse drag started playback")
	}
	cmd := applyMessage(t, &m, click)
	if m.cursor != 4 {
		t.Fatalf("clicked row %d, expected row 4", m.cursor)
	}
	progress, ok := awaitMessage(t, cmd).(playerProgress)
	if !ok {
		t.Fatal("player did not report buffering")
	}
	cmd = applyMessage(t, &m, progress)
	applyMessage(t, &m, tea.KeyMsg{Type: tea.KeyEsc})
	if next := applyMessage(t, &m, tea.KeyMsg{Type: tea.KeyEnter}); next != nil {
		t.Fatal("started playback before the previous player finished")
	}
	for m.player != nil {
		cmd = applyMessage(t, &m, awaitMessage(t, cmd))
	}
	if m.mode != List || m.cursor != 4 || m.message != "Playback cancelled" {
		t.Fatal("playback cancellation did not return to the selected result")
	}
	applyMessage(t, &m, progress)
	if m.playing != "" {
		t.Fatal("stale playback progress changed the status")
	}
}

func TestEmptyResultsIgnorePlaybackKeys(t *testing.T) {
	m := InitialModel("", Config{})
	m.mode = List
	applyMessage(t, &m, tea.WindowSizeMsg{Width: 2, Height: 2})
	for _, key := range []tea.KeyType{tea.KeyDown, tea.KeyEnter, tea.KeyBackspace} {
		if cmd := applyMessage(t, &m, tea.KeyMsg{Type: key}); cmd != nil {
			t.Fatalf("unexpected command for %s", key)
		}
	}
	if cmd := applyMessage(t, &m, tea.MouseMsg{Button: tea.MouseButtonLeft, X: 1, Y: 1}); cmd != nil {
		t.Fatal("empty result started playback")
	}
	if len(strings.Split(m.View(), "\n")) != 2 {
		t.Fatalf("tiny viewport has wrong height: %q", m.View())
	}
}

func TestPlaybackCompletionAndLocalQuit(t *testing.T) {
	m := InitialModel("", Config{WithTorrent: func(_ context.Context, _ string, _ func(string), use func(VideoSession) error) error {
		return use(testVideoSession{
			videos: []stream.Video{{Index: 9}},
			play: func(context.Context, int, func(string)) error {
				return nil
			},
		})
	}})
	m.mode = List
	m.torrents = []interfaces.Torrent{{MagnetLink: "magnet:?test"}}
	cmd := applyMessage(t, &m, tea.KeyMsg{Type: tea.KeyEnter})
	applyMessage(t, &m, awaitMessage(t, cmd))
	if m.mode != List || m.player != nil || m.message != "Playback ended" {
		t.Fatal("normal playback completion did not return to results")
	}
	for _, key := range []tea.KeyMsg{{Type: tea.KeyRunes, Runes: []rune{'q'}}, {Type: tea.KeyCtrlC}} {
		cmd = applyMessage(t, &m, tea.KeyMsg{Type: tea.KeyEnter})
		ctx := m.player.ctx
		quit := applyMessage(t, &m, key)
		if !errors.Is(ctx.Err(), context.Canceled) {
			t.Fatalf("%s did not cancel playback before quitting", key)
		}
		if awaitMessage(t, quit) != tea.Quit() {
			t.Fatalf("%s did not quit", key)
		}
		applyMessage(t, &m, awaitMessage(t, cmd))
	}
}

func TestChooseTwoEpisodesWithinOneTorrentSession(t *testing.T) {
	started := make(chan int, 2)
	finish := make(chan struct{})
	closed := make(chan struct{}, 1)
	m := InitialModel("", Config{WithTorrent: func(_ context.Context, _ string, _ func(string), use func(VideoSession) error) error {
		defer func() { closed <- struct{}{} }()
		return use(testVideoSession{
			videos: []stream.Video{
				{Index: 8, Path: "Season 1/Show.S01E2.mp4"},
				{Index: 3, Path: "Season 1/Show.S01E10.mp4"},
			},
			play: func(ctx context.Context, index int, _ func(string)) error {
				started <- index
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-finish:
					return nil
				}
			},
		})
	}})
	m.mode = List
	m.torrents = []interfaces.Torrent{{Title: "Season 1", MagnetLink: "magnet:?test"}}
	applyMessage(t, &m, tea.WindowSizeMsg{Width: 60, Height: 6})
	cmd := applyMessage(t, &m, tea.KeyMsg{Type: tea.KeyEnter})
	t.Cleanup(m.player.cancel)
	cmd = applyMessage(t, &m, awaitMessage(t, cmd))
	if m.mode != PickVideo || !strings.Contains(m.View(), "Show.S01E2.mp4") || !strings.Contains(m.View(), "Show.S01E10.mp4") {
		t.Fatalf("expected the episode picker, got %q", m.View())
	}
	select {
	case <-started:
		t.Fatal("played a file before it was selected")
	default:
	}
	waitForFile := func(want int) {
		t.Helper()
		select {
		case got := <-started:
			if got != want {
				t.Fatalf("played file %d, want %d", got, want)
			}
		case <-time.After(time.Second):
			t.Fatal("did not start playback")
		}
	}

	applyMessage(t, &m, tea.MouseMsg{Button: tea.MouseButtonLeft, X: 4, Y: 1})
	waitForFile(8)
	applyMessage(t, &m, tea.KeyMsg{Type: tea.KeyEsc})
	cmd = applyMessage(t, &m, awaitMessage(t, cmd))
	if m.mode != PickVideo || m.message != "Playback cancelled" {
		t.Fatal("cancelling the first episode did not return to the picker")
	}

	applyMessage(t, &m, tea.KeyMsg{Type: tea.KeyDown})
	applyMessage(t, &m, tea.KeyMsg{Type: tea.KeyEnter})
	waitForFile(3)
	close(finish)
	cmd = applyMessage(t, &m, awaitMessage(t, cmd))
	if m.mode != PickVideo || m.message != "Playback ended" {
		t.Fatal("ending the second episode did not return to the same picker")
	}

	applyMessage(t, &m, tea.KeyMsg{Type: tea.KeyEsc})
	applyMessage(t, &m, awaitMessage(t, cmd))
	if m.mode != List || m.player != nil || len(closed) != 1 {
		t.Fatal("leaving the picker did not close its torrent session")
	}
}
