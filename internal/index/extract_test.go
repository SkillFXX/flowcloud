package index

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Un faux Tika qui, comme le vrai, refuse l'OCR des GIF.
func TestExtractSpecialCases(t *testing.T) {
	var calls []string
	tika := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		calls = append(calls, r.Method+" "+r.URL.Path)
		if strings.Contains(string(body), "GIF") && !strings.Contains(string(body), "skipOcr") {
			w.WriteHeader(http.StatusUnprocessableEntity)
			return
		}
		io.WriteString(w, "texte")
	}))
	defer tika.Close()
	x := &Indexer{Tika: tika.URL}
	dir := t.TempDir()
	for _, c := range []struct {
		name, content, text string
		size                int64
		calls               []string
	}{
		{name: "vide.txt"},
		{name: "anime.GIF", content: "GIF89a", text: "texte", calls: []string{"POST /tika/config/text", "POST /tika/config/text"}},
		{name: "gros.pptx", size: maxWithSettings + 1, text: "texte", calls: []string{"PUT /tika/text"}},
	} {
		file := filepath.Join(dir, c.name)
		if err := os.WriteFile(file, []byte(c.content), 0o600); err != nil {
			t.Fatal(err)
		}
		if c.size > 0 {
			os.Truncate(file, c.size)
		}
		calls = nil
		text, err := x.extract(context.Background(), file, Settings{OCR: true, Languages: "fra"})
		if err != nil || strings.TrimSpace(text) != c.text || !slices.Equal(calls, c.calls) {
			t.Errorf("%s : texte %q, erreur %v, appels %v", c.name, text, err, calls)
		}
	}
}
