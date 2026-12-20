// Package index tient la base de recherche à jour à partir du disque, qui fait foi.
package index

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"flowcloud/internal/storage"
)

const (
	rescanEvery = 10 * time.Minute // rattrape les changements faits hors de l'application
	maxFileSize = 200 << 20        // au-delà, seul le nom est indexé
	// Un tsvector PostgreSQL est limité à 1 Mo : on garde le début des très longs textes.
	maxText = 400_000
)

var extractable = map[string]bool{}

func init() {
	for _, e := range strings.Fields(`pdf png jpg jpeg tif tiff bmp gif webp
		doc docx xls xlsx ppt pptx odt ods odp rtf epub txt md csv json xml html htm eml msg`) {
		extractable["."+e] = true
	}
}

type Indexer struct {
	DB    *pgxpool.Pool
	Store *storage.Store
	Tika  string // vide = pas d'extraction de contenu

	kick chan struct{}
	// fails compte les échecs d'un fichier alors que Tika répond : il en est la cause.
	fails map[string]int
}

func New(db *pgxpool.Pool, store *storage.Store, tika string) *Indexer {
	return &Indexer{DB: db, Store: store, Tika: strings.TrimRight(tika, "/"), kick: make(chan struct{}, 1), fails: map[string]int{}}
}

// Kick demande un rescan prochain, sans attendre.
func (x *Indexer) Kick() {
	select {
	case x.kick <- struct{}{}:
	default:
	}
}

// Run rescanne et analyse jusqu'à l'annulation du contexte.
func (x *Indexer) Run(ctx context.Context) {
	if err := x.EnsureDirs(ctx); err != nil {
		log.Print("dossiers : ", err)
	}
	go x.extractLoop(ctx)
	go x.processLoop(ctx)
	tick := time.NewTicker(rescanEvery)
	defer tick.Stop()
	for {
		if err := x.Scan(ctx); err != nil && ctx.Err() == nil {
			log.Print("rescan : ", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		case <-x.kick:
			// Regroupe les rafales (envoi de plusieurs fichiers).
			select {
			case <-ctx.Done():
				return
			case <-time.After(2 * time.Second):
			}
		}
	}
}

type identity struct {
	dir                bool
	inode, size, mtime int64
}

// Scan compare chaque espace avec l'index.
func (x *Indexer) Scan(ctx context.Context) error {
	rows, err := x.DB.Query(ctx, `SELECT id, kind, dir FROM spaces`)
	if err != nil {
		return err
	}
	type space struct {
		ID        int64
		Kind, Dir string
	}
	spaces, err := pgx.CollectRows(rows, pgx.RowToStructByPos[space])
	if err != nil {
		return err
	}
	var errs []error
	for _, s := range spaces {
		scan := x.scanSpace
		if s.Kind == "photos" {
			scan = x.scanPhotos
		}
		if err := scan(ctx, s.ID, x.Store.SpaceRoot(s.Kind, s.Dir)); err != nil {
			errs = append(errs, fmt.Errorf("espace %q : %w", s.Dir, err))
		}
	}
	return errors.Join(errs...)
}

func walk(root string) (map[string]identity, error) {
	found := map[string]identity{}
	// Racine absente (disque non monté) ou dossier illisible : on ne touche pas à l'index.
	err := filepath.WalkDir(root, func(full string, d fs.DirEntry, err error) error {
		if err != nil {
			if full != root && errors.Is(err, fs.ErrNotExist) {
				return nil // supprimé pendant le parcours
			}
			return err
		}
		if full == root {
			return nil
		}
		if !storage.ValidName(d.Name()) || !utf8.ValidString(d.Name()) || (!d.IsDir() && !d.Type().IsRegular()) {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		rel, err := filepath.Rel(root, full)
		if err != nil {
			return err
		}
		id := identity{dir: d.IsDir(), inode: storage.Inode(info)}
		if !id.dir {
			id.size, id.mtime = info.Size(), info.ModTime().UnixNano()
		}
		found[filepath.ToSlash(rel)] = id
		return nil
	})
	return found, err
}

func (x *Indexer) scanSpace(ctx context.Context, space int64, root string) error {
	found, err := walk(root)
	if err != nil {
		return err
	}
	// Vignettes devenues inutiles (avant que found ne soit consommée ci-dessous).
	keep := map[string]bool{}
	for _, id := range found {
		keep[fmt.Sprintf("%d-%d-%d", id.inode, id.size, id.mtime)] = true
	}
	x.cleanCache(space, keep)
	return pgx.BeginFunc(ctx, x.DB, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT path, is_dir, inode, size, mtime FROM index_files WHERE space_id = $1`, space)
		if err != nil {
			return err
		}
		stale := map[identity]string{} // identité -> ancien chemin
		var gone []string
		var p string
		var id identity
		_, err = pgx.ForEachRow(rows, []any{&p, &id.dir, &id.inode, &id.size, &id.mtime}, func() error {
			if now, ok := found[p]; ok && now == id {
				delete(found, p)
			} else {
				stale[id] = p
				gone = append(gone, p)
			}
			return nil
		})
		if err != nil {
			return err
		}
		// Les lignes périmées sont mises de côté : un déplacement garde son texte, sans nouvel OCR.
		if _, err := tx.Exec(ctx, `UPDATE index_files SET path = chr(1) || path
			WHERE space_id = $1 AND path = ANY($2)`, space, gone); err != nil {
			return err
		}
		for p, id := range found {
			if old, ok := stale[id]; ok {
				delete(stale, id)
				if _, err := tx.Exec(ctx, `UPDATE index_files SET path = $3 WHERE space_id = $1 AND path = chr(1) || $2`,
					space, old, p); err != nil {
					return err
				}
				continue
			}
			status := "skipped"
			if !id.dir && id.size <= maxFileSize && extractable[strings.ToLower(path.Ext(p))] {
				status = "pending"
			}
			if _, err := tx.Exec(ctx, `INSERT INTO index_files (space_id, path, is_dir, inode, size, mtime, status)
				VALUES ($1, $2, $3, $4, $5, $6, $7)`, space, p, id.dir, id.inode, id.size, id.mtime, status); err != nil {
				return err
			}
		}
		_, err = tx.Exec(ctx, `DELETE FROM index_files WHERE space_id = $1 AND starts_with(path, chr(1))`, space)
		return err
	})
}

func (x *Indexer) extractLoop(ctx context.Context) {
	if x.Tika == "" {
		return
	}
	for {
		settings, err := x.LoadSettings(ctx)
		more := false
		if err == nil && settings.Content {
			more, err = x.ExtractNext(ctx)
		}
		wait := time.Duration(0)
		if err != nil && ctx.Err() == nil {
			log.Print("extraction : ", err)
			wait = 30 * time.Second
		} else if !more {
			wait = 3 * time.Second
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

// errUnavailable : Tika ne répond pas ; le fichier reste à analyser.
var errUnavailable = errors.New("service d'extraction indisponible")

// ExtractNext analyse un fichier en attente. more est faux quand il n'y en a plus.
func (x *Indexer) ExtractNext(ctx context.Context) (more bool, err error) {
	var space int64
	var p, dir string
	var id identity
	err = x.DB.QueryRow(ctx, `SELECT i.space_id, i.path, s.dir, i.inode, i.size, i.mtime FROM index_files i
		JOIN spaces s ON s.id = i.space_id WHERE i.status = 'pending' ORDER BY i.size LIMIT 1`).
		Scan(&space, &p, &dir, &id.inode, &id.size, &id.mtime)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	text, status := "", "done"
	full, err := storage.Resolve(x.Store.SpaceRoot("files", dir), p)
	if err == nil {
		text, err = x.extract(ctx, full)
	}
	if ctx.Err() != nil {
		return false, ctx.Err()
	}
	if errors.Is(err, errUnavailable) {
		if !x.alive(ctx) {
			return false, err
		}
		key := fmt.Sprintf("%d/%s", space, p)
		if x.fails[key]++; x.fails[key] < 3 {
			return false, err
		}
		delete(x.fails, key)
	}
	if err != nil {
		log.Printf("extraction de %q : %v", p, err)
		status = "error"
	}
	// La condition sur l'identité ignore le résultat si le fichier a changé entre-temps.
	_, err = x.DB.Exec(ctx, `UPDATE index_files SET content = $6, status = $7
		WHERE space_id = $1 AND path = $2 AND inode = $3 AND size = $4 AND mtime = $5`,
		space, p, id.inode, id.size, id.mtime, text, status)
	if err != nil && ctx.Err() == nil {
		// Texte refusé par la base (trop de mots distincts…) : ne pas boucler dessus.
		log.Printf("indexation de %q : %v", p, err)
		_, err = x.DB.Exec(ctx, `UPDATE index_files SET status = 'error' WHERE space_id = $1 AND path = $2`, space, p)
	}
	return true, err
}

func (x *Indexer) alive(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, x.Tika+"/version", nil)
	if err != nil {
		return false
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return false
	}
	res.Body.Close()
	return res.StatusCode == http.StatusOK
}

func (x *Indexer) extract(ctx context.Context, full string) (string, error) {
	f, err := os.Open(full)
	if err != nil {
		return "", err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, x.Tika+"/tika/text", io.NopCloser(f))
	if err != nil {
		return "", err
	}
	req.ContentLength = info.Size()
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("%w : %v", errUnavailable, err)
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusNoContent:
		return "", nil
	case res.StatusCode == http.StatusServiceUnavailable:
		return "", errUnavailable
	case res.StatusCode != http.StatusOK:
		return "", errors.New(res.Status)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, maxText))
	if err != nil {
		return "", err
	}
	// PostgreSQL refuse l'octet nul et l'UTF-8 invalide (coupure au milieu d'un caractère).
	return strings.ReplaceAll(strings.ToValidUTF8(string(b), ""), "\x00", ""), nil
}
