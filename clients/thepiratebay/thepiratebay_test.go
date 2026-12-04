package thepiratebay

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestSearch(t *testing.T) {
	const query = "Big Buck Bunny & cats + café?"
	const title = "Bunny & cats + café?"
	const hash = "0123456789abcdef0123456789abcdef01234567"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/q.php" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL)
			http.NotFound(w, r)
			return
		}

		switch got := r.URL.Query().Get("q"); got {
		case query:
			fmt.Fprintf(w, `[
				{"id":"1","name":"Dead","info_hash":"%s","size":"10","seeders":"0","leechers":"0"},
				{"id":"0","name":"No results returned"},
				{"id":"2","size":[]},
				{"id":"3","name":%q,"info_hash":"%s","size":"12","seeders":"2","leechers":"1"},
				{"id":"4","name":"Seeded","info_hash":"%s","size":"14","seeders":"2","leechers":"0"}
			]`, hash, title, hash, hash)
		case "no match":
			fmt.Fprint(w, `[{"id":"0","name":"No results returned"}]`)
		case "bad status":
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
		case "bad JSON":
			fmt.Fprint(w, "[")
		case "oversized":
			fmt.Fprint(w, strings.Repeat(" ", maxResponseBytes+1))
		default:
			t.Errorf("unexpected decoded query: %q", got)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client := New(server.URL + "/api/")
	ctx := context.Background()
	results, err := client.Search(ctx, query)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 3 || results[0].ID != "3" || results[1].ID != "4" || results[2].ID != "1" {
		t.Fatalf("unexpected results or order: %+v", results)
	}
	magnet, err := url.Parse(results[0].MagnetLink)
	if err != nil {
		t.Fatal(err)
	}
	params := magnet.Query()
	if magnet.Scheme != "magnet" || params.Get("dn") != title ||
		params.Get("xt") != "urn:btih:"+hash || len(params["tr"]) != 2 {
		t.Fatalf("unexpected magnet: %s", magnet)
	}

	results, err = client.Search(ctx, "no match")
	if err != nil || len(results) != 0 {
		t.Fatalf("no-match search returned %v, %v", results, err)
	}

	for _, tc := range []struct {
		query string
		error string
	}{
		{"bad status", "HTTP 503"},
		{"bad JSON", "decode"},
		{"oversized", "response exceeds"},
	} {
		t.Run(tc.query, func(t *testing.T) {
			_, err := client.Search(ctx, tc.query)
			if err == nil || !strings.Contains(err.Error(), tc.error) {
				t.Fatalf("expected an error containing %q, got %v", tc.error, err)
			}
		})
	}

	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := client.Search(canceled, query); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context cancellation, got %v", err)
	}
}
