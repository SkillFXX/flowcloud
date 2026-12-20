package office

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDownloadInternalAddress(t *testing.T) {
	ds := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) }))
	defer ds.Close()
	c := Config{URL: "https://bureau.example.org", InternalURL: ds.URL}
	var b bytes.Buffer
	// L'adresse publique reçue est demandée par le réseau interne.
	if err := c.Download(context.Background(), "https://bureau.example.org/cache/x", &b); err != nil || b.String() != "ok" {
		t.Errorf("adresse publique : %v %q", err, b.String())
	}
	if err := c.Download(context.Background(), "https://pirate.example.com/x", &b); err == nil {
		t.Error("un autre serveur doit être refusé")
	}
}
