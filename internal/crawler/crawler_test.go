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
	return crawlSite(t, robots, map[string]string{
		"/": `<a href="/docs/a">a</a><a href="/tag/b">b</a><a href="/file.pdf">c</a>`,
	}, configure)
}

// crawlSite serves pages (path to HTML body, other paths get a page without
// links), crawls it from "/" and returns the requested paths.
func crawlSite(t *testing.T, robots string, pages map[string]string, configure func(*config.Config)) []string {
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
		body, ok := pages[r.URL.Path]
		if !ok {
			body = "<p>page</p>"
		}
		fmt.Fprintf(w, "<html>%s</html>", body)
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

func TestDepthCountsLinkSteps(t *testing.T) {
	// A chain of pages, one link step apart, using relative links.
	pages := map[string]string{
		"/":  `<a href="1">next</a>`,
		"/1": `<a href="2">next</a>`,
		"/2": `<a href="3">next</a>`,
		"/3": `<a href="4">next</a>`,
	}
	cases := []struct {
		depth int
		want  []string
	}{
		{0, []string{"/"}},
		{1, []string{"/", "/1"}},
		{3, []string{"/", "/1", "/2", "/3"}},
	}
	for _, c := range cases {
		t.Run(fmt.Sprint(c.depth), func(t *testing.T) {
			got := crawlSite(t, "", pages, func(cfg *config.Config) { cfg.MaxDepth = c.depth })
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("requested %v, want %v", got, c.want)
			}
		})
	}
}

func TestDepthUsesShortestPath(t *testing.T) {
	// /b is one step from the start page, but is also linked from /a, which
	// comes first. /c is therefore two steps away and within depth 2.
	pages := map[string]string{
		"/":  `<a href="/a">a</a><a href="/b">b</a>`,
		"/a": `<a href="/b">b</a>`,
		"/b": `<a href="/c">c</a>`,
	}
	got := crawlSite(t, "", pages, func(cfg *config.Config) { cfg.MaxDepth = 2 })
	want := []string{"/", "/a", "/b", "/c"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("requested %v, want %v", got, want)
	}
}
