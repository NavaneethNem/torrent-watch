package ui

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/charmbracelet/lipgloss"
	"github.com/inhies/go-bytesize"
	"github.com/mattn/go-runewidth"
	"github.com/muesli/reflow/truncate"
	"github.com/muesli/reflow/wrap"
)

var selectedStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("12"))

var terminalSequence = regexp.MustCompile(`(?:\x1b\[|\x{009b})[0-?]*[ -/]*[@-~]|(?:\x1b[\]PX^_]|[\x{0090}\x{0098}\x{009d}-\x{009f}])[^\x07\x1b\x{009c}]*(?:\x07|\x1b\\|\x{009c})|\x1b[ -/]*[0-~]`)

func cleanLine(value string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case unicode.IsSpace(r):
			return ' '
		case unicode.IsControl(r), unicode.Is(unicode.Cf, r):
			return -1
		default:
			return r
		}
	}, terminalSequence.ReplaceAllString(value, ""))
}

func fit(value string, width int) string {
	if width < 1 {
		return ""
	}
	return runewidth.Truncate(value, width, "…")
}

func (m Model) View() string {
	if m.height <= 0 || m.width <= 0 {
		return ""
	}
	header := "Enter a query and press Enter"
	switch m.mode {
	case List:
		header = "Torrent results"
		if m.query != "" {
			header = fmt.Sprintf("%d results for %s", len(m.torrents), m.query)
		}
	case ShowDescription:
		header = m.torrents[m.cursor].Title
	case ShowFiles:
		header = "Files for " + m.torrents[m.cursor].Title
	case PickVideo:
		header = "Choose a video · " + m.torrents[m.cursor].Title
	}
	lines := []string{fit(cleanLine(header), m.width)}
	body := m.bodyLines()
	for row := 0; row < m.contentHeight(); row++ {
		if row < len(body) {
			lines = append(lines, body[row])
		} else {
			lines = append(lines, "")
		}
	}
	return strings.Join(append(lines, m.footer()...), "\n")
}

func (m Model) bodyLines() []string {
	switch m.mode {
	case Search:
		if m.width < 4 {
			return []string{fit(cleanLine(m.searchInput.Value()), m.width)}
		}
		return []string{truncate.String(m.searchInput.View(), uint(m.width))}
	case ShowDescription, ShowFiles:
		lines := m.detailLines()
		start := minInt(m.detailStart, len(lines))
		end := minInt(start+m.contentHeight(), len(lines))
		return lines[start:end]
	case PickVideo:
		end := minInt(m.videoOffset+m.contentHeight(), len(m.videos))
		lines := make([]string, 0, end-m.videoOffset)
		for row := m.videoOffset; row < end; row++ {
			lines = append(lines, m.videoLine(row))
		}
		return lines
	}

	if len(m.torrents) == 0 {
		message := "Press s to search"
		if m.query != "" {
			message = "No matches. Press s to search again."
		}
		return []string{fit(message, m.width)}
	}
	end := minInt(m.listOffset+m.contentHeight(), len(m.torrents))
	lines := make([]string, 0, end-m.listOffset)
	for row := m.listOffset; row < end; row++ {
		lines = append(lines, m.resultLine(row))
	}
	return lines
}

func (m Model) videoLine(index int) string {
	video := m.videos[index]
	label := filepath.Base(video.Path)
	if directory := filepath.Dir(video.Path); directory != "." {
		label += " · " + directory
	}
	available := m.width - 2
	size := ""
	if m.width >= 48 && video.Size > 0 {
		size = "  " + bytesize.New(float64(video.Size)).String()
		available -= runewidth.StringWidth(size)
	}
	label = fit(cleanLine(label), available)
	if size != "" {
		label += strings.Repeat(" ", available-runewidth.StringWidth(label)) + size
	}
	if m.videoCursor == index {
		return selectedStyle.Render(fit("> "+label, m.width))
	}
	return fit("  "+label, m.width)
}

func (m Model) resultLine(index int) string {
	torrent := m.torrents[index]
	title := cleanLine(torrent.Title)
	cursor := " "
	if index == m.cursor {
		cursor = ">"
	}
	prefix := fmt.Sprintf("%s %d ", cursor, index)
	if m.width < 14 {
		prefix = cursor
	}
	stats := fmt.Sprintf("  %s  S:%d L:%d", torrent.GetPrettySize(), torrent.Seeders, torrent.Leechers)
	if m.width >= 68 {
		if timestamp, err := strconv.ParseInt(torrent.Uploaded, 10, 64); err == nil {
			stats += "  " + time.Unix(timestamp, 0).UTC().Format("2006-01-02")
		}
	}
	titleWidth := m.width - runewidth.StringWidth(prefix) - runewidth.StringWidth(stats)
	if titleWidth < 12 {
		stats = ""
		titleWidth = m.width - runewidth.StringWidth(prefix)
	}
	title = fit(title, titleWidth)
	if stats != "" {
		title += strings.Repeat(" ", titleWidth-runewidth.StringWidth(title))
	}
	line := fit(prefix+title+stats, m.width)
	if index == m.cursor {
		return selectedStyle.Render(line)
	}
	return line
}

func (m Model) detailLines() []string {
	if m.detail != nil {
		return []string{fit("Loading details…", m.width)}
	}
	torrent := m.torrents[m.cursor]
	if m.mode == ShowFiles {
		if len(torrent.Files) == 0 {
			return []string{fit("No file details available", m.width)}
		}
		lines := make([]string, 0, len(torrent.Files))
		for _, file := range torrent.Files {
			size := "  " + file.GetPrettySize()
			available := m.width - runewidth.StringWidth(size)
			if available < 8 {
				lines = append(lines, fit(cleanLine(file.Name), m.width))
			} else {
				lines = append(lines, fit(cleanLine(file.Name), available)+size)
			}
		}
		return lines
	}
	if torrent.Description == "" {
		return []string{fit("No description available", m.width)}
	}
	description := terminalSequence.ReplaceAllString(torrent.Description, "")
	var lines []string
	for _, paragraph := range strings.Split(strings.ReplaceAll(description, "\r\n", "\n"), "\n") {
		wrapped := wrap.String(cleanLine(paragraph), maxInt(1, m.width))
		for _, line := range strings.Split(wrapped, "\n") {
			lines = append(lines, fit(line, m.width))
		}
	}
	return lines
}

func (m Model) footer() []string {
	if m.height < 3 {
		return nil
	}
	status := m.message
	if m.player != nil && (m.mode != PickVideo || m.videoCancel != nil) {
		status = "Esc cancel · " + m.playing
	} else if status == "" && m.number != "" && m.mode == List {
		status = "Row " + m.number
	}
	lines := []string{fit(cleanLine(status), m.width)}
	if m.height < 4 {
		return lines
	}
	hints := "↑↓ move · Enter/click play · s search · ? help · q quit"
	switch m.mode {
	case Search:
		hints = "Enter search · Esc back · Ctrl+C quit"
	case ShowDescription, ShowFiles:
		hints = "↑↓ scroll · Esc results · ? help · q quit"
	case PickVideo:
		hints = "↑↓ move · Enter/click play · Esc results"
		if m.videoCancel != nil {
			hints = "Close mpv to choose another video"
		}
	}
	lines = append(lines, fit(hints, m.width))
	if m.mode != Search && m.mode != PickVideo && m.showHelp && m.height >= 7 {
		lines = append(lines,
			fit("d description · f files · c copy magnet", m.width),
			fit("g source page · o open magnet · t download", m.width),
			fit("j/k move · PgUp/PgDn scroll · digits select row", m.width))
	}
	if m.config.Debug && m.height >= 8 {
		lines = append(lines, fit(fmt.Sprintf("Row %d · Offset %d", m.cursor, m.listOffset), m.width))
	}
	return lines
}

func (m Model) contentHeight() int {
	return maxInt(0, m.height-1-len(m.footer()))
}

func (m *Model) move(delta int) {
	if m.mode == PickVideo {
		m.videoCursor = minInt(maxInt(0, m.videoCursor+delta), len(m.videos)-1)
		m.revealVideo()
		return
	}
	if m.mode != List {
		m.scroll(delta)
		return
	}
	m.cursor = minInt(maxInt(0, m.cursor+delta), maxInt(0, len(m.torrents)-1))
	m.number = ""
	m.revealCursor()
}

func (m *Model) scroll(delta int) {
	if m.mode == PickVideo {
		height := maxInt(1, m.contentHeight())
		m.videoOffset = minInt(maxInt(0, m.videoOffset+delta), maxInt(0, len(m.videos)-height))
		m.videoCursor = minInt(maxInt(m.videoCursor, m.videoOffset), minInt(len(m.videos)-1, m.videoOffset+height-1))
		return
	}
	if m.mode == List {
		m.listOffset += delta
	} else {
		m.detailStart += delta
	}
	m.clampOffsets()
	if m.mode == List && len(m.torrents) > 0 {
		lastVisible := minInt(len(m.torrents)-1, m.listOffset+maxInt(1, m.contentHeight())-1)
		m.cursor = minInt(maxInt(m.cursor, m.listOffset), lastVisible)
		m.number = ""
	}
}

func (m *Model) clampOffsets() {
	m.listOffset = minInt(maxInt(0, m.listOffset), maxInt(0, len(m.torrents)-m.contentHeight()))
	if m.mode == ShowDescription || m.mode == ShowFiles {
		m.detailStart = minInt(maxInt(0, m.detailStart), maxInt(0, len(m.detailLines())-m.contentHeight()))
	}
}

func (m *Model) revealCursor() {
	height := maxInt(1, m.contentHeight())
	m.listOffset = minInt(m.listOffset, m.cursor)
	m.listOffset = maxInt(m.listOffset, m.cursor-height+1)
	m.clampOffsets()
}

func (m *Model) revealVideo() {
	height := maxInt(1, m.contentHeight())
	offset := minInt(m.videoOffset, m.videoCursor)
	offset = maxInt(offset, m.videoCursor-height+1)
	m.videoOffset = minInt(offset, maxInt(0, len(m.videos)-height))
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
