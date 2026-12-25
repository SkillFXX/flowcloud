package index

import (
	"strings"
	"testing"
)

func TestPagesText(t *testing.T) {
	got, err := pagesText(strings.NewReader(`<html><head><title>x</title></head><body><div class="page"><p></p><p>Un &amp; un</p></div>
<div class="page"><p>Deux<br/>lignes</p><div class="annotation"><a href="x">lien</a></div></div></body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	pages := strings.Split(got, PageBreak)
	if len(pages) != 2 || strings.TrimSpace(pages[0]) != "Un & un" || !strings.Contains(pages[1], "Deux\nlignes") || !strings.Contains(pages[1], "lien") {
		t.Errorf("pages : %q", pages)
	}
	if long, _ := pagesText(strings.NewReader("<body>" + strings.Repeat("<p>é</p>", maxText))); len(long) > maxText {
		t.Errorf("texte non limité : %d", len(long))
	}
}
