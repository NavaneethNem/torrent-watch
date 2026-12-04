package stream

import (
	"context"
	"crypto/rand"
	"fmt"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/anacrolix/torrent"
)

var videoTypes = map[string]string{
	".avi":  "video/x-msvideo",
	".flv":  "video/x-flv",
	".m2ts": "video/mp2t",
	".m4v":  "video/mp4",
	".mkv":  "video/x-matroska",
	".mov":  "video/quicktime",
	".mp4":  "video/mp4",
	".mpeg": "video/mpeg",
	".mpg":  "video/mpeg",
	".ogv":  "video/ogg",
	".ts":   "video/mp2t",
	".vob":  "video/mpeg",
	".webm": "video/webm",
	".wmv":  "video/x-ms-wmv",
}

func videoType(path string) string {
	return videoTypes[strings.ToLower(filepath.Ext(path))]
}

func serveVideo(ctx context.Context, file *torrent.File) (string, func(), error) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return "", nil, fmt.Errorf("start local playback server: %w", err)
	}

	streamCtx, cancel := context.WithCancel(ctx)
	path := "/watch/" + rand.Text() + "/video" + strings.ToLower(filepath.Ext(file.DisplayPath()))
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) {
		reader := file.NewReader()
		defer reader.Close()
		reader.SetContext(r.Context())
		reader.SetReadahead(readerReadahead)

		w.Header().Set("Content-Type", videoType(file.DisplayPath()))
		http.ServeContent(w, r, "", time.Time{}, reader)
	})
	server := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		BaseContext:       func(net.Listener) context.Context { return streamCtx },
	}
	go server.Serve(listener)

	stop := func() {
		cancel()
		shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancelShutdown()
		if err := server.Shutdown(shutdownCtx); err != nil {
			server.Close()
		}
	}
	return "http://" + listener.Addr().String() + path, stop, nil
}
