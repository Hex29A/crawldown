package crawler

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sort"
	"sync"
	"testing"

	"github.com/hex29a/crawldown/internal/config"
	"github.com/hex29a/crawldown/internal/logger"
	"github.com/hex29a/crawldown/internal/output"
)

// crawl runs a crawl against a small local site and returns the requested paths.
func crawl(t *testing.T, robots string, configure func(*config.Config)) []string {
	t.Helper()
	var mu sync.Mutex
	var paths []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			fmt.Fprint(w, robots)
			return
		}
		mu.Lock()
		paths = append(paths, r.URL.Path)
		mu.Unlock()
		w.Header().Set("Content-Type", "text/html")
		if r.URL.Path == "/" {
			fmt.Fprint(w, `<html><a href="/docs/a">a</a><a href="/tag/b">b</a><a href="/file.pdf">c</a></html>`)
			return
		}
		fmt.Fprint(w, "<html><p>page</p></html>")
	}))
	defer server.Close()

	cfg := config.New()
	cfg.StartURL = server.URL + "/"
	cfg.OutputDir = t.TempDir()
	cfg.Delay = 0
	configure(cfg)
	log, err := logger.New(cfg.OutputDir, false)
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	out, err := output.New(cfg.OutputDir, cfg.StartURL)
	if err != nil {
		t.Fatal(err)
	}
	if err := New(cfg, log, out).Start(); err != nil {
		t.Fatal(err)
	}
	sort.Strings(paths)
	return paths
}

func TestPatterns(t *testing.T) {
	cases := []struct {
		name             string
		include, exclude []string
		want             []string
	}{
		{"wildcard exclude", nil, []string{"*/tag/*", "*.pdf"}, []string{"/", "/docs/a"}},
		{"wildcard include", []string{"*/docs/*"}, nil, []string{"/", "/docs/a"}},
		{"path pattern", []string{"/docs/*"}, nil, []string{"/", "/docs/a"}},
		{"plain substring", nil, []string{"/tag/", ".pdf"}, []string{"/", "/docs/a"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := crawl(t, "", func(cfg *config.Config) {
				cfg.IncludePatterns, cfg.ExcludePatterns = c.include, c.exclude
			})
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("requested %v, want %v", got, c.want)
			}
		})
	}
}

func TestRobotsTxtIsRespected(t *testing.T) {
	got := crawl(t, "User-agent: *\nDisallow: /tag/\n", func(*config.Config) {})
	want := []string{"/", "/docs/a", "/file.pdf"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("requested %v, want %v", got, want)
	}
}
