package stream

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/anacrolix/torrent"
)

const (
	startupTimeout  = 60 * time.Second
	readerReadahead = 8 << 20
)

// Play streams the main video in a magnet or local .torrent file until mpv exits.
func Play(ctx context.Context, source string, status func(string)) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	player, err := findPlayer()
	if err != nil {
		return err
	}
	session, err := Open(ctx, source, status)
	if err != nil {
		return err
	}
	defer session.Close()

	index := mainVideo(session.files)
	if index < 0 {
		return errors.New("this torrent has no supported video files")
	}
	return session.play(ctx, index, player, status)
}

func findPlayer() (string, error) {
	player, err := exec.LookPath("mpv")
	if err != nil {
		return "", errors.New("mpv is required for playback. Install mpv and try again")
	}
	return player, nil
}

func addTorrent(client *torrent.Client, source string) (*torrent.Torrent, error) {
	switch {
	case strings.HasPrefix(strings.ToLower(source), "magnet:"):
		item, err := client.AddMagnet(source)
		if err != nil {
			return nil, fmt.Errorf("open magnet link: %w", err)
		}
		return item, nil
	case strings.EqualFold(filepath.Ext(source), ".torrent"):
		item, err := client.AddTorrentFromFile(source)
		if err != nil {
			return nil, fmt.Errorf("open .torrent file: %w", err)
		}
		return item, nil
	default:
		return nil, errors.New("expected a magnet link or a local .torrent file")
	}
}

func mainVideo(files []*torrent.File) int {
	largest, main := -1, -1
	for index, file := range files {
		if !isVideo(file) {
			continue
		}
		if largest < 0 || file.Length() > files[largest].Length() {
			largest = index
		}
		if !isExtra(strings.ToLower(file.DisplayPath())) && (main < 0 || file.Length() > files[main].Length()) {
			main = index
		}
	}
	if main >= 0 {
		return main
	}
	return largest
}

func videoTitle(file *torrent.File) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.In(r, unicode.Cf) {
			return ' '
		}
		return r
	}, filepath.Base(file.DisplayPath()))
}

func bufferStart(ctx context.Context, file *torrent.File) error {
	bufferCtx, cancel := context.WithTimeout(ctx, startupTimeout)
	defer cancel()

	reader := file.NewReader()
	defer reader.Close()
	reader.SetContext(bufferCtx)
	reader.SetReadahead(readerReadahead)
	var firstByte [1]byte
	// The reader waits until the piece containing the first byte is verified.
	if _, err := io.ReadFull(reader, firstByte[:]); err != nil {
		if bufferCtx.Err() != nil {
			return waitError(ctx, "video data")
		}
		return fmt.Errorf("buffer video: %w", err)
	}
	return nil
}

func waitError(ctx context.Context, waitingFor string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return fmt.Errorf("timed out waiting for %s. Try a result with more seeders", waitingFor)
}

func playVideo(ctx context.Context, player string, file *torrent.File, status func(string)) error {
	streamURL, stop, err := serveVideo(ctx, file)
	if err != nil {
		return err
	}
	defer stop()

	title := videoTitle(file)
	reportStatus(status, "Playing "+title)
	command := exec.CommandContext(ctx, player,
		"--no-input-terminal", "--idle=no", "--keep-open=no", "--network-timeout=30",
		"--msg-level=all=error", "--force-media-title="+title, "--", streamURL)
	var stderr bytes.Buffer
	command.Stderr = &stderr
	if err := command.Run(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if detail := strings.Join(strings.Fields(stderr.String()), " "); detail != "" {
			return fmt.Errorf("mpv playback: %s", detail)
		}
		return fmt.Errorf("mpv playback: %w", err)
	}
	return nil
}
