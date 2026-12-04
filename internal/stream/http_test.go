package stream

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/anacrolix/torrent"
	"github.com/anacrolix/torrent/bencode"
	"github.com/anacrolix/torrent/metainfo"
)

func TestStreamPeerRangesBeforeTorrentCompletes(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()

	seedConfig := torrent.TestingConfig(t)
	seedConfig.Seed = true
	seedConfig.MaxAllocPeerRequestDataPerConn = torrent.NewDefaultClientConfig().MaxAllocPeerRequestDataPerConn
	source := filepath.Join(seedConfig.DataDir, "video.mp4")
	data := make([]byte, 3*readerReadahead)
	for i := 0; i < len(data); i += 64 << 10 {
		binaryPiece := fmt.Appendf(nil, "piece-%04d", i>>16)
		copy(data[i:], binaryPiece)
	}
	if err := os.WriteFile(source, data, 0600); err != nil {
		t.Fatal(err)
	}
	info := metainfo.Info{PieceLength: 64 << 10}
	if err := info.BuildFromFilePath(source); err != nil {
		t.Fatal(err)
	}
	infoBytes, err := bencode.Marshal(info)
	if err != nil {
		t.Fatal(err)
	}
	meta := &metainfo.MetaInfo{InfoBytes: infoBytes}

	seed, err := torrent.NewClient(seedConfig)
	if err != nil {
		t.Fatal(err)
	}
	defer seed.Close()
	seeded, err := seed.AddTorrent(meta)
	if err != nil {
		t.Fatal(err)
	}
	if err := seeded.VerifyDataContext(ctx); err != nil {
		t.Fatal(err)
	}

	hash := meta.HashInfoBytes()
	magnet := meta.Magnet(&hash, &info)
	magnet.Params = url.Values{"x.pe": {fmt.Sprintf("127.0.0.1:%d", seed.LocalPort())}}
	session, err := Open(ctx, magnet.String(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	videos := session.Videos()
	if len(videos) != 1 {
		t.Fatalf("Videos() = %+v, want one playable video", videos)
	}
	video := session.files[videos[0].Index]
	if err := bufferStart(ctx, video); err != nil {
		t.Fatal(err)
	}
	streamURL, stop, err := serveVideo(ctx, video)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()

	head, err := http.NewRequestWithContext(ctx, http.MethodHead, streamURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	headers, err := http.DefaultClient.Do(head)
	if err != nil {
		t.Fatal(err)
	}
	headers.Body.Close()
	if headers.StatusCode != http.StatusOK || headers.ContentLength != int64(len(data)) {
		t.Fatalf("HEAD returned status %d and length %d", headers.StatusCode, headers.ContentLength)
	}

	for _, offset := range []int{0, len(data) - (64 << 10)} {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, streamURL, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", offset, offset+15))
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		got, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusPartialContent || !bytes.Equal(got, data[offset:offset+16]) {
			t.Fatalf("range at %d returned status %d and body %q", offset, resp.StatusCode, got)
		}
	}
	if completed := video.BytesCompleted(); completed >= video.Length() {
		t.Fatal("range reads should not require completing the torrent")
	}
}
