package stream

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"sync"

	"github.com/anacrolix/torrent"
)

// Video describes a playable file. Index is its position in the torrent metadata.
type Video struct {
	Index int
	Path  string
	Size  int64
}

// Session holds the torrent client and its storage across file selection and playback.
type Session struct {
	client *torrent.Client
	folder string
	files  []*torrent.File

	mu     sync.Mutex
	closed bool
	cancel context.CancelFunc
}

// Open fetches torrent metadata without requesting video data.
func Open(ctx context.Context, source string, status func(string)) (*Session, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	folder, err := os.MkdirTemp("", "torrent-watch-")
	if err != nil {
		return nil, fmt.Errorf("create temporary torrent storage: %w", err)
	}

	config := torrent.NewDefaultClientConfig().SetListenAddr(":0")
	config.DataDir = folder
	config.Seed = false
	config.NoDefaultPortForwarding = true
	config.Slogger = slog.New(slog.DiscardHandler)
	client, err := torrent.NewClient(config)
	if err != nil {
		os.RemoveAll(folder)
		return nil, fmt.Errorf("start BitTorrent client: %w", err)
	}

	session := &Session{client: client, folder: folder}
	reportStatus(status, "Looking for peers and torrent metadata…")
	item, err := addTorrent(client, strings.TrimSpace(source))
	if err != nil {
		session.Close()
		return nil, err
	}
	metadataCtx, cancel := context.WithTimeout(ctx, startupTimeout)
	defer cancel()
	select {
	case <-item.GotInfo():
		if err := ctx.Err(); err != nil {
			session.Close()
			return nil, err
		}
		session.files = item.Files()
		return session, nil
	case <-metadataCtx.Done():
		session.Close()
		return nil, waitError(ctx, "torrent metadata")
	}
}

// Play streams the selected video until mpv exits or playback is canceled.
func (s *Session) Play(ctx context.Context, index int, status func(string)) error {
	return s.play(ctx, index, "", status)
}

func (s *Session) play(ctx context.Context, index int, player string, status func(string)) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if index < 0 || index >= len(s.files) || !isVideo(s.files[index]) {
		return fmt.Errorf("no playable video at torrent file index %d", index)
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	s.mu.Lock()
	if s.closed || s.cancel != nil {
		s.mu.Unlock()
		return errors.New("torrent session is closed or already playing")
	}
	s.cancel = cancel
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.cancel = nil
		if s.closed {
			s.cleanup()
		}
	}()

	if player == "" {
		var err error
		player, err = findPlayer()
		if err != nil {
			return err
		}
	}
	file := s.files[index]
	reportStatus(status, "Buffering "+videoTitle(file))
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := bufferStart(ctx, file); err != nil {
		return err
	}
	return playVideo(ctx, player, file, status)
}

// Close cancels active playback and releases the client and temporary storage.
// If playback is active, it releases those resources as playback returns.
func (s *Session) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	s.closed = true
	if s.cancel != nil {
		s.cancel()
		return
	}
	s.cleanup()
}

func (s *Session) cleanup() {
	s.client.Close()
	os.RemoveAll(s.folder)
}

func reportStatus(status func(string), message string) {
	if status != nil {
		status(message)
	}
}
