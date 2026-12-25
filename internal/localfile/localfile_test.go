package localfile

import "testing"

func TestIsLocalPath(t *testing.T) {
	for in, want := range map[string]bool{
		"https://example.com/page.html": false,
		"HTTP://example.com/page.htm":   false,
		"page.html":                     true,
		"./saved":                       true,
		"file:///tmp/a.html":            true,
	} {
		if got := IsLocalPath(in); got != want {
			t.Errorf("IsLocalPath(%q) = %v, want %v", in, got, want)
		}
	}
}
