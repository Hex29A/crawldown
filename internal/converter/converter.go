package converter

import (
	"fmt"
	"strings"
	"time"

	md "github.com/JohannesKaufmann/html-to-markdown"
	"gopkg.in/yaml.v3"
)

// ToMarkdown converts HTML to markdown
func ToMarkdown(html string) (string, error) {
	converter := md.NewConverter("", true, nil)
	markdown, err := converter.ConvertString(html)
	if err != nil {
		return "", err
	}

	return cleanMarkdown(markdown), nil
}

// FormatWithFrontmatter adds frontmatter to markdown
func FormatWithFrontmatter(title, url, markdown, excerpt string) string {
	// The YAML library quotes and escapes whatever the page put in these values.
	// Marshalling a struct of strings and a time cannot fail.
	meta, _ := yaml.Marshal(struct {
		SourceURL string    `yaml:"source_url"`
		Title     string    `yaml:"title"`
		CrawledAt time.Time `yaml:"crawled_at"`
		Excerpt   string    `yaml:"excerpt,omitempty"`
	}{url, title, time.Now().UTC().Truncate(time.Second), strings.ReplaceAll(excerpt, "\n", " ")})

	frontmatter := "---\n" + string(meta) + "---\n\n"

	// Ensure title as H1
	content := strings.TrimSpace(markdown)
	if !strings.HasPrefix(content, fmt.Sprintf("# %s", title)) {
		content = fmt.Sprintf("# %s\n\n%s", title, content)
	}

	return frontmatter + content
}

func cleanMarkdown(markdown string) string {
	// Remove excessive blank lines
	lines := strings.Split(markdown, "\n")
	var cleaned []string
	prevBlank := false

	for _, line := range lines {
		isBlank := strings.TrimSpace(line) == ""
		if isBlank {
			if !prevBlank {
				cleaned = append(cleaned, "")
			}
			prevBlank = true
		} else {
			cleaned = append(cleaned, line)
			prevBlank = false
		}
	}

	return strings.TrimSpace(strings.Join(cleaned, "\n"))
}
