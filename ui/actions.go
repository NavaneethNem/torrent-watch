package ui

import (
	"context"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/NavaneethNem/torrent-watch/interfaces"
	"github.com/atotto/clipboard"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/skratchdot/open-golang/open"
)

func (m *Model) torrentAction(key string, torrent interfaces.Torrent) tea.Cmd {
	switch key {
	case "c":
		return func() tea.Msg {
			if err := clipboard.WriteAll(torrent.MagnetLink); err != nil {
				return actionResult{message: "Could not copy magnet link", err: err}
			}
			return actionResult{message: "Magnet link copied"}
		}
	case "g":
		client := m.clientFor(torrent)
		return func() tea.Msg {
			if err := client.NavigateTo(torrent); err != nil {
				return actionResult{message: "Could not open source page", err: err}
			}
			return actionResult{message: "Opened source page"}
		}
	case "o":
		if !strings.HasPrefix(torrent.MagnetLink, "magnet:?") {
			m.message = "No valid magnet link"
			return nil
		}
		quit := !m.config.Persist && m.player == nil
		return func() tea.Msg {
			if err := open.Run(torrent.MagnetLink); err != nil {
				return actionResult{message: "Could not open magnet link", err: err}
			}
			return actionResult{message: "Opened magnet link", quit: quit}
		}
	case "t":
		m.message = "Downloading .torrent…"
		ctx, folder := m.config.Context, m.config.DownloadFolder
		return func() tea.Msg {
			path, err := downloadTorrent(ctx, folder, torrent)
			if err != nil {
				return actionResult{message: "Could not download .torrent", err: err}
			}
			return actionResult{message: "Downloaded " + path}
		}
	}
	return nil
}

func downloadTorrent(ctx context.Context, folder string, torrent interfaces.Torrent) (string, error) {
	hash, err := hex.DecodeString(torrent.InfoHash)
	if err != nil || len(hash) != 20 {
		return "", fmt.Errorf("invalid info hash")
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet,
		"https://itorrents.org/torrent/"+torrent.InfoHash+".torrent", nil)
	if err != nil {
		return "", err
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download server returned %s", response.Status)
	}

	title := strings.NewReplacer("/", "_", "\\", "_").Replace(cleanLine(torrent.Title))
	title = strings.TrimSpace(title)
	if title == "" || title == "." || title == ".." {
		title = torrent.InfoHash
	}
	path := filepath.Join(folder, title+".torrent")
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return "", err
	}
	_, copyErr := io.Copy(file, response.Body)
	closeErr := file.Close()
	if copyErr != nil || closeErr != nil {
		os.Remove(path)
		if copyErr != nil {
			return "", copyErr
		}
		return "", closeErr
	}
	return path, nil
}
