package ui

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/NavaneethNem/torrent-watch/interfaces"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

func InitialModel(query string, config Config) Model {
	if config.Context == nil {
		config.Context = context.Background()
	}

	input := textinput.New()
	input.Placeholder = "Search torrents"
	input.SetValue(cleanLine(query))
	focus := input.Focus()
	m := Model{config: config, mode: Search, searchInput: input, width: 80}
	m.initial = focus
	if strings.TrimSpace(query) != "" {
		m.initial = tea.Batch(focus, m.beginSearch())
	}
	return m
}

func (m Model) Init() tea.Cmd {
	return m.initial
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	m.initial = nil
	var cmd tea.Cmd
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.searchInput.Width = maxInt(1, m.width-3)
		m.searchInput.SetCursor(m.searchInput.Cursor())
		if m.mode == List {
			m.revealCursor()
		} else if m.mode == PickVideo {
			m.revealVideo()
		} else {
			m.clampOffsets()
		}
	case tea.KeyMsg:
		if msg.String() == "ctrl+c" || (msg.String() == "q" && m.mode != Search) {
			cmd = m.quit()
			return m, cmd
		}
		cmd = m.handleKey(msg)
	case tea.MouseMsg:
		cmd = m.handleMouse(msg)
	case searchResult:
		if msg.request == m.search {
			m.search.cancel()
			m.search = nil
			if msg.err != nil {
				m.message = "Search failed: " + msg.err.Error()
			} else {
				m.torrents, m.query = msg.torrents, msg.query
				m.cursor, m.listOffset, m.number = 0, 0, ""
				m.message = ""
				m.showList()
			}
		}
	case detailResult:
		if msg.request == m.detail {
			m.detail.cancel()
			m.detail = nil
			if msg.err != nil {
				m.message = "Could not load details: " + msg.err.Error()
			} else {
				torrent := &m.torrents[m.cursor]
				if m.mode == ShowFiles {
					torrent.Files = msg.files
					if torrent.Files == nil {
						torrent.Files = []interfaces.TorrentFile{}
					}
				} else {
					torrent.Description = msg.description
				}
				m.message = ""
			}
			m.clampOffsets()
		}
	case playerProgress, playerDone, videoChoices, videoDone:
		cmd = m.updatePlayback(msg)
	case actionResult:
		if msg.err != nil {
			m.message = msg.message + ": " + msg.err.Error()
		} else if msg.quit && m.player == nil {
			cmd = m.quit()
		} else {
			m.message = msg.message
		}
	default:
		if m.mode == Search {
			cmd = m.updateSearchInput(msg)
		}
	}
	return m, cmd
}

func (m *Model) handleKey(msg tea.KeyMsg) tea.Cmd {
	key := msg.String()
	if key == "esc" {
		switch {
		case m.mode == PickVideo:
			m.stopVideo()
		case m.player != nil:
			m.player.cancel()
			m.playing = "Stopping playback…"
		case m.mode != List:
			m.showList()
			m.message = ""
		default:
			return m.quit()
		}
		return nil
	}
	if m.mode == Search {
		if key == "enter" {
			return m.beginSearch()
		}
		return m.updateSearchInput(msg)
	}

	if m.mode == PickVideo && key == "enter" {
		m.playSelectedVideo()
		return nil
	}
	switch key {
	case "s":
		if m.player != nil {
			return nil
		}
		m.cancelDetail()
		m.mode = Search
		m.searchInput.SetValue(m.query)
		m.message = ""
		return m.searchInput.Focus()
	case "?":
		if m.mode == PickVideo {
			return nil
		}
		m.showHelp = !m.showHelp
		m.clampOffsets()
		if m.mode == List {
			m.revealCursor()
		}
		return nil
	case "up", "k":
		m.move(-1)
		return nil
	case "down", "j":
		m.move(1)
		return nil
	case "pgup":
		m.move(-maxInt(1, m.contentHeight()))
		return nil
	case "pgdown":
		m.move(maxInt(1, m.contentHeight()))
		return nil
	}
	if m.mode == PickVideo || len(m.torrents) == 0 {
		return nil
	}
	torrent := m.torrents[m.cursor]
	switch key {
	case "enter":
		if m.mode == List && m.number != "" {
			index, err := strconv.Atoi(m.number)
			if err != nil || index >= len(m.torrents) {
				m.message = "No result at row " + m.number
				return nil
			}
		}
		return m.beginPlayback(torrent)
	case "d":
		return m.beginDetail(ShowDescription, torrent)
	case "f":
		return m.beginDetail(ShowFiles, torrent)
	case "c", "g", "o", "t":
		return m.torrentAction(key, torrent)
	}
	if m.mode == List {
		switch key {
		case "0", "1", "2", "3", "4", "5", "6", "7", "8", "9":
			if len(m.number) >= len(strconv.Itoa(len(m.torrents)-1)) {
				m.number = ""
			}
			m.number += key
		case "backspace":
			if m.number != "" {
				m.number = m.number[:len(m.number)-1]
			}
		default:
			return nil
		}
		if index, err := strconv.Atoi(m.number); err == nil && index < len(m.torrents) {
			m.cursor = index
			m.revealCursor()
		}
	}
	return nil
}

func (m *Model) handleMouse(msg tea.MouseMsg) tea.Cmd {
	mouse := tea.MouseEvent(msg)
	if mouse.Action != tea.MouseActionPress || m.mode == Search {
		return nil
	}
	switch mouse.Button {
	case tea.MouseButtonWheelUp:
		m.scroll(-3)
	case tea.MouseButtonWheelDown:
		m.scroll(3)
	case tea.MouseButtonLeft:
		if mouse.Y < 1 || mouse.Y > m.contentHeight() || mouse.X < 0 || mouse.X >= m.width {
			return nil
		}
		if m.mode == PickVideo {
			row := m.videoOffset + mouse.Y - 1
			if row < len(m.videos) && m.videoCancel == nil {
				m.videoCursor = row
				m.playSelectedVideo()
			}
			return nil
		}
		if m.mode != List {
			return nil
		}
		row := m.listOffset + mouse.Y - 1
		if row < len(m.torrents) {
			m.cursor, m.number = row, ""
			return m.beginPlayback(m.torrents[row])
		}
	}
	return nil
}

func (m *Model) updateSearchInput(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	m.searchInput, cmd = m.searchInput.Update(msg)
	if value := m.searchInput.Value(); value != cleanLine(value) {
		m.searchInput.SetValue(cleanLine(value))
	}
	return cmd
}

func (m *Model) beginSearch() tea.Cmd {
	query := strings.TrimSpace(m.searchInput.Value())
	if query == "" {
		m.message = "Enter a search query"
		return nil
	}
	m.cancelSearch()
	ctx, cancel := context.WithCancel(m.config.Context)
	req := &request{cancel}
	m.search, m.message = req, fmt.Sprintf("Searching for %q…", query)
	client := m.config.Client
	return func() tea.Msg {
		torrents, err := client.Search(ctx, query)
		return searchResult{request: req, query: query, torrents: torrents, err: err}
	}
}

func (m *Model) beginDetail(mode Mode, torrent interfaces.Torrent) tea.Cmd {
	m.cancelDetail()
	m.mode, m.detailStart, m.message = mode, 0, ""
	if (mode == ShowFiles && torrent.Files != nil) || (mode == ShowDescription && torrent.Description != "") {
		return nil
	}
	ctx, cancel := context.WithCancel(m.config.Context)
	req := &request{cancel}
	m.detail, m.message = req, "Loading details…"
	client := m.clientFor(torrent)
	return func() tea.Msg {
		result := detailResult{request: req}
		if mode == ShowFiles {
			result.files, result.err = client.FetchTorrentFiles(ctx, torrent)
		} else {
			result.description, result.err = client.FetchTorrentDescription(ctx, torrent)
		}
		return result
	}
}

func (m *Model) clientFor(torrent interfaces.Torrent) interfaces.Client {
	if torrent.Client != nil {
		return torrent.Client
	}
	return m.config.Client
}

func (m *Model) showList() {
	m.cancelSearch()
	m.cancelDetail()
	m.searchInput.Blur()
	m.mode = List
	m.revealCursor()
}

func (m *Model) cancelSearch() {
	if m.search != nil {
		m.search.cancel()
		m.search = nil
	}
}

func (m *Model) cancelDetail() {
	if m.detail != nil {
		m.detail.cancel()
		m.detail = nil
	}
}

func (m *Model) quit() tea.Cmd {
	m.cancelSearch()
	m.cancelDetail()
	if m.player != nil {
		m.player.cancel()
	}
	return tea.Quit
}
