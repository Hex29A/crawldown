package extractor

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestExcerptIsCutBetweenCharacters(t *testing.T) {
	_, _, excerpt, err := Extract("<p>a"+strings.Repeat("å", 300)+"</p>", "")
	if err != nil {
		t.Fatal(err)
	}
	if !utf8.ValidString(excerpt) || excerpt != "a"+strings.Repeat("å", 199)+"..." {
		t.Errorf("bad excerpt: %q", excerpt)
	}
}

func TestTitleIsOneLine(t *testing.T) {
	title, _, _, err := Extract("<title>\n  First\n  second </title>", "")
	if err != nil {
		t.Fatal(err)
	}
	if title != "First second" {
		t.Errorf("title = %q", title)
	}
}
