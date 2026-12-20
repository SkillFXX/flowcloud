package media

import (
	"os"
	"path/filepath"
	"testing"
)

func TestIsPicture(t *testing.T) {
	for content, ok := range map[string]bool{
		"\xff\xd8\xff\xe0 jpeg": true, "\x89PNG\r\n": true, "%PDF-1.7": true,
		"\x00\x00\x00\x18ftypheic": true, "RIFF\x00\x00\x00\x00WEBP": true,
		"<svg xmlns='http://www.w3.org/2000/svg'/>": false, "<?xml version='1.0'?>": false,
		"#EXTM3U\n": false, "push graphic-context": false, "": false,
	} {
		f := filepath.Join(t.TempDir(), "x")
		os.WriteFile(f, []byte(content), 0o600)
		if got := isPicture(f) == nil; got != ok {
			t.Errorf("%q : %v", content, got)
		}
	}
}
