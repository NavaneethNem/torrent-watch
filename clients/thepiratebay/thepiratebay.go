package thepiratebay

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/NavaneethNem/torrent-watch/interfaces"
	"github.com/skratchdot/open-golang/open"
)

const (
	defaultBaseURL   = "https://apibay.org"
	defaultSiteURL   = "https://thepiratebay.org"
	maxResponseBytes = 4 << 20
)

// Public discovery trackers from https://ngosang.github.io/trackerslist/trackers_best.txt.
var discoveryTrackers = []string{
	"udp://tracker.opentrackr.org:1337/announce",
	"udp://open.stealth.si:80/announce",
}

type pirateBay struct {
	baseURL    string
	httpClient *http.Client
}

// New creates a Pirate Bay client. An empty baseURL uses https://apibay.org.
func New(baseURL string) interfaces.Client {
	if baseURL == "" {
		baseURL = defaultBaseURL
	}
	return &pirateBay{
		baseURL:    strings.TrimRight(baseURL, "/"),
		httpClient: &http.Client{Timeout: 10 * time.Second},
	}
}

func (p *pirateBay) Search(ctx context.Context, query string) ([]interfaces.Torrent, error) {
	var rows []json.RawMessage
	if err := p.fetchJSON(ctx, "q.php", url.Values{"q": {query}}, &rows); err != nil {
		return nil, err
	}
	if rows == nil {
		return nil, fmt.Errorf("apibay search: expected an array of results")
	}

	torrents := make([]interfaces.Torrent, 0, len(rows))
	for _, row := range rows {
		var result pirateBayTorrent
		if err := json.Unmarshal(row, &result); err != nil || result.ID == "0" {
			continue
		}
		torrent, ok := result.convert(p)
		if ok {
			torrents = append(torrents, torrent)
		}
	}
	sort.SliceStable(torrents, func(i, j int) bool {
		return torrents[i].Seeders > 0 && torrents[j].Seeders == 0
	})
	return torrents, nil
}

func (p pirateBayTorrent) convert(client interfaces.Client) (interfaces.Torrent, bool) {
	id, idErr := strconv.ParseUint(p.ID, 10, 64)
	if idErr != nil || id == 0 || strings.TrimSpace(p.Name) == "" || len(p.InfoHash) != 40 {
		return interfaces.Torrent{}, false
	}
	if _, err := hex.DecodeString(p.InfoHash); err != nil {
		return interfaces.Torrent{}, false
	}

	size, sizeErr := strconv.Atoi(p.Size)
	seeders, seedersErr := strconv.Atoi(p.Seeders)
	leechers, leechersErr := strconv.Atoi(p.Leechers)
	if sizeErr != nil || seedersErr != nil || leechersErr != nil || size < 0 || seeders < 0 || leechers < 0 {
		return interfaces.Torrent{}, false
	}

	params := url.Values{"dn": {p.Name}, "tr": discoveryTrackers}
	return interfaces.Torrent{
		Client:     client,
		ID:         p.ID,
		Title:      p.Name,
		InfoHash:   p.InfoHash,
		MagnetLink: "magnet:?xt=urn:btih:" + p.InfoHash + "&" + params.Encode(),
		Size:       size,
		Uploaded:   p.Added,
		Seeders:    seeders,
		Leechers:   leechers,
	}, true
}

func (p *pirateBay) NavigateTo(torrent interfaces.Torrent) error {
	params := url.Values{"id": {torrent.ID}}
	if err := open.Run(defaultSiteURL + "/description.php?" + params.Encode()); err != nil {
		return fmt.Errorf("open torrent page: %w", err)
	}
	return nil
}

func (p *pirateBay) FetchTorrentDescription(ctx context.Context, torrent interfaces.Torrent) (string, error) {
	var details pirateBayTorrentDetails
	err := p.fetchJSON(ctx, "t.php", url.Values{"id": {torrent.ID}}, &details)
	return details.Descr, err
}

func (p *pirateBay) FetchTorrentFiles(ctx context.Context, torrent interfaces.Torrent) ([]interfaces.TorrentFile, error) {
	var rows []json.RawMessage
	if err := p.fetchJSON(ctx, "f.php", url.Values{"id": {torrent.ID}}, &rows); err != nil {
		return nil, err
	}

	files := make([]interfaces.TorrentFile, 0, len(rows))
	for _, row := range rows {
		var file pirateBayTorrentFile
		if err := json.Unmarshal(row, &file); err != nil || len(file.Name) == 0 || len(file.Size) == 0 {
			continue
		}
		files = append(files, interfaces.TorrentFile{Name: file.Name[0], Size: file.Size[0]})
	}
	return files, nil
}

func (p *pirateBay) fetchJSON(ctx context.Context, path string, params url.Values, dest any) error {
	endpoint, err := url.Parse(p.baseURL)
	if err != nil {
		return fmt.Errorf("parse apibay base URL: %w", err)
	}
	endpoint = endpoint.JoinPath(path)
	query := endpoint.Query()
	for key, values := range params {
		query[key] = values
	}
	endpoint.RawQuery = query.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return fmt.Errorf("build apibay %s request: %w", path, err)
	}
	resp, err := p.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("request apibay %s: %w", path, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("request apibay %s: HTTP %d", path, resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return fmt.Errorf("read apibay %s response: %w", path, err)
	}
	if len(body) > maxResponseBytes {
		return fmt.Errorf("apibay %s response exceeds %d bytes", path, maxResponseBytes)
	}
	if err := json.Unmarshal(body, dest); err != nil {
		return fmt.Errorf("decode apibay %s response: %w", path, err)
	}
	return nil
}
