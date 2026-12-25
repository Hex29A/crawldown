package output

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSavePageNeverOverwrites(t *testing.T) {
	m, err := New(t.TempDir(), "https://example.com")
	if err != nil {
		t.Fatal(err)
	}
	titles := []string{"a 2", "a", "a", "a", "Index", ""}
	var paths []string
	for _, title := range titles {
		p, err := m.SavePage("https://example.com/", title, "body of "+title)
		if err != nil {
			t.Fatal(err)
		}
		paths = append(paths, p)
	}
	index, err := m.CreateIndex()
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{index: true}
	for i, p := range paths {
		if seen[p] {
			t.Errorf("title %q reused file %s", titles[i], filepath.Base(p))
		}
		seen[p] = true
		data, _ := os.ReadFile(p)
		if !strings.HasPrefix(string(data), "body of "+titles[i]) {
			t.Errorf("content of %s was overwritten", filepath.Base(p))
		}
	}
}

func TestSlugifyTransliterates(t *testing.T) {
	for in, want := range map[string]string{
		"Öl å ät":         "ol-a-at",
		"Café Ærø Straße": "cafe-aero-strasse",
		"A\tB\nC":         "a-b-c",
	} {
		if got := slugify(in); got != want {
			t.Errorf("slugify(%q) = %q, want %q", in, got, want)
		}
	}
}
