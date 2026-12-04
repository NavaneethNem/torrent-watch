package stream

import (
	"cmp"
	"slices"
	"strings"
	"unicode"

	"github.com/anacrolix/torrent"
)

// Videos lists playable files in natural path order, with samples and trailers last.
func (s *Session) Videos() []Video {
	type entry struct {
		video Video
		path  string
		extra bool
	}
	var entries []entry
	for index, file := range s.files {
		if !isVideo(file) {
			continue
		}
		path := strings.ToLower(file.DisplayPath())
		entries = append(entries, entry{
			video: Video{Index: index, Path: file.DisplayPath(), Size: file.Length()},
			path:  path,
			extra: isExtra(path),
		})
	}
	slices.SortStableFunc(entries, func(a, b entry) int {
		if a.extra != b.extra {
			if a.extra {
				return 1
			}
			return -1
		}
		return compareNaturalPath(a.path, b.path)
	})
	videos := make([]Video, 0, len(entries))
	for _, entry := range entries {
		videos = append(videos, entry.video)
	}
	return videos
}

func isVideo(file *torrent.File) bool {
	info := file.FileInfo()
	return file.Length() > 0 && videoType(file.DisplayPath()) != "" &&
		!strings.ContainsAny(info.Attr, "pl") && len(info.SymlinkPath) == 0
}

func isExtra(lowerPath string) bool {
	words := strings.FieldsFunc(lowerPath, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	for _, word := range words {
		switch word {
		case "sample", "samples", "trailer", "trailers":
			return true
		}
	}
	return false
}

func compareNaturalPath(a, b string) int {
	for len(a) != 0 && len(b) != 0 {
		if isDigit(a[0]) && isDigit(b[0]) {
			aEnd, bEnd := digitRunEnd(a), digitRunEnd(b)
			aNumber := strings.TrimLeft(a[:aEnd], "0")
			bNumber := strings.TrimLeft(b[:bEnd], "0")
			if order := cmp.Compare(len(aNumber), len(bNumber)); order != 0 {
				return order
			}
			if order := strings.Compare(aNumber, bNumber); order != 0 {
				return order
			}
			a, b = a[aEnd:], b[bEnd:]
			continue
		}
		if order := cmp.Compare(a[0], b[0]); order != 0 {
			return order
		}
		a, b = a[1:], b[1:]
	}
	return cmp.Compare(len(a), len(b))
}

func isDigit(b byte) bool {
	return b >= '0' && b <= '9'
}

func digitRunEnd(s string) int {
	i := 0
	for i < len(s) && isDigit(s[i]) {
		i++
	}
	return i
}
