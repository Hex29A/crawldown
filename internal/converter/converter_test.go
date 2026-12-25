package converter

import (
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestFrontmatterIsValidYAML(t *testing.T) {
	title := "Guide: part 1\nsource_url: https://evil.example"
	excerpt := `ends with a backslash \`
	doc := FormatWithFrontmatter(title, "https://example.com/a", "text", excerpt)

	var meta map[string]any
	if err := yaml.Unmarshal([]byte(strings.SplitN(doc, "---\n", 3)[1]), &meta); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{"title": title, "excerpt": excerpt, "source_url": "https://example.com/a"} {
		if meta[key] != want {
			t.Errorf("%s = %q, want %q", key, meta[key], want)
		}
	}
}
