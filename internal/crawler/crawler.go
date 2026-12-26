package crawler

import (
	"crypto/tls"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/gocolly/colly/v2"
	"github.com/hex29a/crawldown/internal/config"
	"github.com/hex29a/crawldown/internal/converter"
	"github.com/hex29a/crawldown/internal/extractor"
	"github.com/hex29a/crawldown/internal/logger"
	"github.com/hex29a/crawldown/internal/output"
)

// Crawler handles website crawling
type Crawler struct {
	config  *config.Config
	logger  *logger.Logger
	output  *output.Manager
	visited map[string]bool
	queue   []pendingLink
}

// pendingLink is a link waiting to be visited from the page it was found on.
type pendingLink struct {
	page *colly.Request
	href string
}

// New creates a new Crawler
func New(cfg *config.Config, log *logger.Logger, out *output.Manager) *Crawler {
	return &Crawler{
		config:  cfg,
		logger:  log,
		output:  out,
		visited: make(map[string]bool),
	}
}

// Start begins the crawling process
func (c *Crawler) Start() error {
	c.logger.Info("Starting crawl from %s", c.config.StartURL)
	c.logger.Info("Max depth: %d", c.config.MaxDepth)
	c.logger.Info("Allowed domains: %v", c.getAllowedDomains())

	collector := c.createCollector()

	// Handle HTML pages
	collector.OnHTML("html", func(e *colly.HTMLElement) {
		c.processPage(e)
	})

	// Handle errors
	collector.OnError(func(r *colly.Response, err error) {
		if r.StatusCode == 429 {
			c.logger.PageFailed(r.Request.URL.String(),
				fmt.Sprintf("HTTP 429 Too Many Requests - site has anti-bot protection. "+
					"Try: save the page in your browser and use crawldown with the local file path instead. "+
					"Example: crawldown page.html --source-url %s", r.Request.URL.String()))
		} else {
			c.logger.PageFailed(r.Request.URL.String(), err.Error())
		}
	})

	// Start crawling
	if err := collector.Visit(c.config.StartURL); err != nil {
		if errors.Is(err, colly.ErrRobotsTxtBlocked) {
			return fmt.Errorf("failed to start crawl: %w (use --ignore-robots to override)", err)
		}
		return fmt.Errorf("failed to start crawl: %w", err)
	}

	// One page at a time and breadth first, so that every page is reached by
	// its shortest path and the depth limit counts link steps from the start.
	collector.Wait()
	for len(c.queue) > 0 {
		next := c.queue[0]
		c.queue = c.queue[1:]
		if err := next.page.Visit(next.href); errors.Is(err, colly.ErrRobotsTxtBlocked) {
			c.logger.PageSkipped(next.page.AbsoluteURL(next.href), "blocked by robots.txt")
		}
		collector.Wait()
	}

	// Create index (only in normal mode)
	if !c.output.IsMergeMode() {
		c.logger.Info("Creating index file...")
		indexPath, err := c.output.CreateIndex()
		if err != nil {
			return fmt.Errorf("failed to create index: %w", err)
		}
		c.logger.Info("Created index at %s", indexPath)
	}

	return nil
}

func (c *Crawler) createCollector() *colly.Collector {
	options := []colly.CollectorOption{
		// colly counts the start page as depth 1 and treats 0 as unlimited
		colly.MaxDepth(c.config.MaxDepth + 1),
		// colly v2.1.0 is asynchronous whatever the argument to Async is
		colly.Async(),
	}

	// Add allowed domains
	allowedDomains := c.getAllowedDomains()
	if len(allowedDomains) > 0 {
		options = append(options, colly.AllowedDomains(allowedDomains...))
	}

	collector := colly.NewCollector(options...)

	// Configure TLS if needed
	if c.config.InsecureTLS {
		collector.WithTransport(&http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		})
	}

	// Set rate limit
	collector.Limit(&colly.LimitRule{
		DomainGlob:  "*",
		Delay:       c.config.Delay,
		RandomDelay: c.config.Delay / 2,
	})

	// Set user agent
	collector.UserAgent = c.config.UserAgent

	// colly ignores robots.txt unless told otherwise
	collector.IgnoreRobotsTxt = c.config.IgnoreRobots

	collector.AllowURLRevisit = false

	// Handle links
	collector.OnHTML("a[href]", func(e *colly.HTMLElement) {
		link := e.Attr("href")
		absoluteURL := e.Request.AbsoluteURL(link)

		// Check if should follow
		if c.shouldCrawl(absoluteURL) {
			c.queue = append(c.queue, pendingLink{page: e.Request, href: link})
		}
	})

	return collector
}

func (c *Crawler) processPage(e *colly.HTMLElement) {
	pageURL := e.Request.URL.String()

	// Check if already visited
	if c.visited[pageURL] {
		return
	}
	c.visited[pageURL] = true

	// Get HTML
	html, err := e.DOM.Html()
	if err != nil {
		c.logger.PageFailed(pageURL, fmt.Sprintf("failed to get HTML: %v", err))
		return
	}

	// Extract content
	title, contentHTML, excerpt, err := extractor.Extract(html, pageURL)
	if err != nil {
		c.logger.PageFailed(pageURL, fmt.Sprintf("extraction failed: %v", err))
		return
	}

	// Convert to markdown
	markdown, err := converter.ToMarkdown(contentHTML)
	if err != nil {
		c.logger.PageFailed(pageURL, fmt.Sprintf("conversion failed: %v", err))
		return
	}

	if c.output.IsMergeMode() {
		// Merge mode: buffer clean markdown (no frontmatter)
		if err := c.output.BufferPage(pageURL, title, markdown); err != nil {
			c.logger.PageFailed(pageURL, fmt.Sprintf("buffer failed: %v", err))
			return
		}
		c.logger.PageCrawled(pageURL)
		c.logger.Info("Buffered for merge: %s", title)
	} else {
		// Normal mode: format with frontmatter and save individually
		finalMarkdown := converter.FormatWithFrontmatter(title, pageURL, markdown, excerpt)

		filePath, err := c.output.SavePage(pageURL, title, finalMarkdown)
		if err != nil {
			c.logger.PageFailed(pageURL, fmt.Sprintf("save failed: %v", err))
			return
		}

		c.logger.PageCrawled(pageURL)
		c.logger.Info("Saved to %s", filePath)
	}
}

func (c *Crawler) shouldCrawl(urlStr string) bool {
	// Parse URL
	parsed, err := url.Parse(urlStr)
	if err != nil {
		return false
	}

	// Check if already visited
	normalizedURL := normalizeURL(urlStr)
	if c.visited[normalizedURL] {
		return false
	}

	// Check exclude patterns
	for _, pattern := range c.config.ExcludePatterns {
		if matchPattern(pattern, parsed) {
			c.logger.PageSkipped(urlStr, fmt.Sprintf("matches exclude pattern: %s", pattern))
			return false
		}
	}

	// Check include patterns (if specified)
	if len(c.config.IncludePatterns) > 0 {
		matches := false
		for _, pattern := range c.config.IncludePatterns {
			if matchPattern(pattern, parsed) {
				matches = true
				break
			}
		}
		if !matches {
			c.logger.PageSkipped(urlStr, "does not match include patterns")
			return false
		}
	}

	// Check if domain is allowed
	domain := parsed.Hostname()
	allowedDomains := c.getAllowedDomains()
	for _, allowed := range allowedDomains {
		if domain == allowed {
			return true
		}
	}

	return false
}

// matchPattern reports whether a URL matches an include or exclude pattern.
// Without "*" the pattern is a substring of the URL. With "*" it has to match
// the whole URL, or the path and query when the pattern starts with "/".
func matchPattern(pattern string, u *url.URL) bool {
	target := u.String()
	if !strings.Contains(pattern, "*") {
		return strings.Contains(target, pattern)
	}
	if strings.HasPrefix(pattern, "/") {
		target = u.RequestURI()
	}
	expr := "^" + strings.ReplaceAll(regexp.QuoteMeta(pattern), `\*`, ".*") + "$"
	matched, _ := regexp.MatchString(expr, target)
	return matched
}

func (c *Crawler) getAllowedDomains() []string {
	domains := []string{}

	// Add starting domain
	if parsed, err := url.Parse(c.config.StartURL); err == nil {
		domains = append(domains, parsed.Hostname())
	}

	// Add configured domains
	domains = append(domains, c.config.AllowedDomains...)

	return domains
}

func normalizeURL(urlStr string) string {
	parsed, err := url.Parse(urlStr)
	if err != nil {
		return urlStr
	}

	// Remove fragment
	parsed.Fragment = ""

	// Normalize path (remove trailing slash except for root)
	if parsed.Path != "/" && strings.HasSuffix(parsed.Path, "/") {
		parsed.Path = strings.TrimSuffix(parsed.Path, "/")
	}

	return parsed.String()
}
