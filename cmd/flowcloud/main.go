package main

import (
	"cmp"
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"flowcloud/internal/api"
	"flowcloud/internal/db"
	"flowcloud/internal/index"
	"flowcloud/internal/office"
	"flowcloud/internal/storage"
	"flowcloud/web"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	loadEnv(".env")
	addr := cmp.Or(os.Getenv("FLOWCLOUD_ADDR"), "127.0.0.1:8090")
	url := cmp.Or(os.Getenv("FLOWCLOUD_DB"),
		"postgres://flowcloud:flowcloud-dev-only@127.0.0.1:5433/flowcloud?sslmode=disable")

	pool, err := db.Open(ctx, url)
	if err != nil {
		log.Fatal("base de données : ", err)
	}
	defer pool.Close()
	store, err := storage.New(cmp.Or(os.Getenv("FLOWCLOUD_DATA"), "data"))
	if err != nil {
		log.Fatal("stockage : ", err)
	}

	// TIKA_URL vide ou "off" : recherche sur les noms seulement.
	tika := cmp.Or(os.Getenv("TIKA_URL"), "http://127.0.0.1:9998")
	if tika == "off" {
		tika = ""
	}
	indexer := index.New(pool, store, tika)
	// Avant d'ouvrir le site : les photos des anciennes versions rejoignent « Mes fichiers ».
	if err := indexer.MoveLibraries(ctx); err != nil {
		log.Print("reprise des photos : ", err)
	}
	go indexer.Run(ctx)

	commit, date := installed()
	app := &api.Server{Changed: indexer.Kick, Revision: commit, Released: date, ContentState: indexer.State, DB: pool, Store: store, Web: web.Files(), Locales: web.Locales(), Secure: os.Getenv("FLOWCLOUD_SECURE") == "1",
		Office: office.Config{URL: os.Getenv("ONLYOFFICE_URL"), InternalURL: os.Getenv("ONLYOFFICE_INTERNAL_URL"), Secret: os.Getenv("ONLYOFFICE_JWT_SECRET"),
			PublicURL: os.Getenv("FLOWCLOUD_PUBLIC_URL")}}
	go app.Housekeep(ctx)
	go app.MailLoop(ctx)
	go app.EmbedLoop(ctx)
	go app.ThumbLoop(ctx)
	// Pas de délai global de lecture/écriture : les gros transferts sont longs.
	srv := &http.Server{Addr: addr, Handler: app.Handler(), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute}
	go func() {
		<-ctx.Done()
		c, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		srv.Shutdown(c)
	}()
	log.Printf("FlowCloud sur http://%s", addr)
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}
