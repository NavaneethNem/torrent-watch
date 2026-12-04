package stream

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/anacrolix/torrent"
	"github.com/anacrolix/torrent/bencode"
	"github.com/anacrolix/torrent/metainfo"
)

func TestSessionVideosAndSelection(t *testing.T) {
	info := metainfo.Info{
		Name:        "Season Pack",
		PieceLength: 16 << 10,
		Files: []metainfo.FileInfo{
			{Path: []string{"Season 2", "S01E10.MKV"}, Length: 10},
			{Path: []string{"Season 2", "S01E2.mkv"}, Length: 2},
			{Path: []string{"A", "Samples", "clip.mkv"}, Length: 100},
			{Path: []string{"Season 2", "S01E1.srt"}, Length: 1},
			{Path: []string{"Season 2", "S01E3.mp4"}},
			{Path: []string{"Season 10", "S01E1.webm"}, Length: 1},
			{Path: []string{"season 2", "s01e2.MKV"}, Length: 3},
			{Path: []string{"A", "Trailer.mp4"}, Length: 50},
		},
	}
	if err := info.GeneratePieces(func(file metainfo.FileInfo) (io.ReadCloser, error) {
		return io.NopCloser(strings.NewReader(strings.Repeat("x", int(file.Length)))), nil
	}); err != nil {
		t.Fatal(err)
	}
	infoBytes, err := bencode.Marshal(info)
	if err != nil {
		t.Fatal(err)
	}
	torrentPath := filepath.Join(t.TempDir(), "season.torrent")
	torrentFile, err := os.Create(torrentPath)
	if err != nil {
		t.Fatal(err)
	}
	meta := metainfo.MetaInfo{InfoBytes: infoBytes}
	writeErr := meta.Write(torrentFile)
	closeErr := torrentFile.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		t.Fatal(err)
	}

	openCtx, cancelOpen := context.WithCancel(context.Background())
	defer cancelOpen()
	session, err := Open(openCtx, torrentPath, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	cancelOpen()
	want := []Video{
		{Index: 1, Path: "Season 2/S01E2.mkv", Size: 2},
		{Index: 6, Path: "season 2/s01e2.MKV", Size: 3},
		{Index: 0, Path: "Season 2/S01E10.MKV", Size: 10},
		{Index: 5, Path: "Season 10/S01E1.webm", Size: 1},
		{Index: 2, Path: "A/Samples/clip.mkv", Size: 100},
		{Index: 7, Path: "A/Trailer.mp4", Size: 50},
	}
	if got := session.Videos(); !slices.Equal(got, want) {
		t.Fatalf("Videos() = %+v, want %+v", got, want)
	}
	for _, state := range session.files[0].Torrent().PieceStateRuns() {
		if state.Priority != torrent.PiecePriorityNone {
			t.Fatalf("Open prioritized video data: %+v", state)
		}
	}
	if got := mainVideo(session.files); got != 0 {
		t.Fatalf("mainVideo() = %d, want 0", got)
	}
	for _, index := range []int{-1, 3, 4, len(info.Files)} {
		err := session.Play(t.Context(), index, func(message string) {
			t.Fatalf("index %d started playback: %s", index, message)
		})
		if err == nil || !strings.Contains(err.Error(), "no playable video") {
			t.Fatalf("Play(%d) = %v, want invalid index error", index, err)
		}
	}

	var status string
	// Stop at the buffering notification so no player or peer connection is needed.
	err = session.play(t.Context(), want[0].Index, "unused-player", func(message string) {
		status = message
		session.Close()
	})
	if !errors.Is(err, context.Canceled) || status != "Buffering S01E2.mkv" {
		t.Fatalf("selected playback returned %v and status %q", err, status)
	}
	if _, err := os.Stat(session.folder); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("temporary storage still present after Close: %v", err)
	}
}
