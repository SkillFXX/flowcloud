// Package index tient la base de recherche à jour à partir du disque, qui fait foi.
package index

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"flowcloud/internal/storage"
)

const (
	rescanEvery = 10 * time.Minute // rattrape les changements faits hors de l'application
	maxFileSize = 200 << 20        // au-delà, seul le nom est indexé
	// Tika refuse au-delà de 50 Mo l'envoi qui porte les réglages.
	maxWithSettings = 45 << 20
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

	// État du service, relevé au plus toutes les 20 secondes.
	stateMu sync.Mutex
	stateAt time.Time
	stateOK bool

	kick    chan struct{}
	failing sync.Mutex
	// fails compte les échecs d'un fichier alors que Tika répond : il en est la cause.
	fails map[fileKey]int
}

func New(db *pgxpool.Pool, store *storage.Store, tika string) *Indexer {
	return &Indexer{DB: db, Store: store, Tika: strings.TrimRight(tika, "/"), kick: make(chan struct{}, 1), fails: map[fileKey]int{}}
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

// fileKey désigne un document à analyser.
type fileKey struct {
	space int64
	path  string
}

func (x *Indexer) extractLoop(ctx context.Context) {
	if x.Tika == "" {
		return
	}
	var settings Settings
	dispatch(ctx, "extraction",
		func() (n int, err error) {
			settings, err = x.LoadSettings(ctx)
			if !settings.Content {
				return 0, err
			}
			return settings.Documents, err
		},
		func(busy []fileKey) (fileKey, bool, error) { return x.nextFile(ctx, busy) },
		func(key fileKey) error { return x.extractOne(ctx, key, settings) })
}

// nextFile choisit le prochain document hors de ceux en cours, les plus petits d'abord.
func (x *Indexer) nextFile(ctx context.Context, busy []fileKey) (key fileKey, found bool, err error) {
	spaces, paths := make([]int64, len(busy)), make([]string, len(busy))
	for i, k := range busy {
		spaces[i], paths[i] = k.space, k.path
	}
	err = x.DB.QueryRow(ctx, `SELECT space_id, path FROM index_files i WHERE status = 'pending'
		AND NOT EXISTS (SELECT 1 FROM unnest($1::bigint[], $2::text[]) AS b(space_id, path)
			WHERE b.space_id = i.space_id AND b.path = i.path)
		ORDER BY size LIMIT 1`, spaces, paths).Scan(&key.space, &key.path)
	if errors.Is(err, pgx.ErrNoRows) {
		return key, false, nil
	}
	return key, err == nil, err
}

// errUnavailable : Tika ne répond pas ; le fichier reste à analyser.
var errUnavailable = errors.New("service d'extraction indisponible")

// ExtractNext analyse un fichier en attente. more est faux quand il n'y en a plus.
func (x *Indexer) ExtractNext(ctx context.Context) (more bool, err error) {
	settings, err := x.LoadSettings(ctx)
	if err != nil {
		return false, err
	}
	key, found, err := x.nextFile(ctx, nil)
	if !found {
		return false, err
	}
	if err := x.extractOne(ctx, key, settings); err != nil {
		return false, err
	}
	return true, nil
}

func (x *Indexer) extractOne(ctx context.Context, key fileKey, settings Settings) error {
	space, p := key.space, key.path
	var dir string
	var id identity
	err := x.DB.QueryRow(ctx, `SELECT s.dir, i.inode, i.size, i.mtime FROM index_files i
		JOIN spaces s ON s.id = i.space_id WHERE i.space_id = $1 AND i.path = $2`, space, p).
		Scan(&dir, &id.inode, &id.size, &id.mtime)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // disparu entre-temps
	}
	if err != nil {
		return err
	}
	text, status := "", "done"
	full, err := storage.Resolve(x.Store.SpaceRoot("files", dir), p)
	if err == nil {
		text, err = x.extract(ctx, full, settings)
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if errors.Is(err, errUnavailable) {
		if !x.alive(ctx) || x.countFailure(key) < 3 {
			return err
		}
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
	return err
}

// countFailure compte les échecs d'un fichier alors que Tika répond ; au troisième, il est écarté.
func (x *Indexer) countFailure(key fileKey) int {
	x.failing.Lock()
	defer x.failing.Unlock()
	x.fails[key]++
	n := x.fails[key]
	if n >= 3 {
		delete(x.fails, key)
	}
	return n
}

// State : « unconfigured » sans Tika, « down » s'il ne répond pas, sinon « ok » (vérifié toutes les 20 s).
func (x *Indexer) State(ctx context.Context) string {
	if x.Tika == "" {
		return "unconfigured"
	}
	x.stateMu.Lock()
	defer x.stateMu.Unlock()
	if time.Since(x.stateAt) > 20*time.Second {
		x.stateOK, x.stateAt = x.alive(ctx), time.Now()
	}
	if !x.stateOK {
		return "down"
	}
	return "ok"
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

// extract demande le texte à Tika avec les réglages d'OCR du moment.
func (x *Indexer) extract(ctx context.Context, full string, settings Settings) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Minute)
	defer cancel()
	info, err := os.Stat(full)
	if err != nil {
		return "", err
	}
	// Tika refuse un fichier vide : il n'y a simplement rien à indexer.
	if info.Size() == 0 {
		return "", nil
	}
	// Les gros fichiers partent sans réglages : OCR et langues de tika-config.json.
	if info.Size() > maxWithSettings {
		return x.extractPlain(ctx, full)
	}
	ocr := map[string]any{"skipOcr": true}
	if settings.OCR {
		ocr = map[string]any{"language": settings.Languages}
	}
	config, err := json.Marshal(map[string]any{"tesseract-ocr-parser": ocr})
	if err != nil {
		return "", err
	}
	f, err := os.Open(full)
	if err != nil {
		return "", err
	}
	// Le fichier est transmis au fil de l'eau, sans tenir en mémoire.
	body, pipe := io.Pipe()
	form := multipart.NewWriter(pipe)
	go func() {
		defer f.Close()
		part, err := form.CreateFormFile("file", "document")
		if err == nil {
			_, err = io.Copy(part, f)
		}
		if err == nil {
			part, err = form.CreatePart(textproto.MIMEHeader{
				"Content-Disposition": {`form-data; name="config"`}, "Content-Type": {"application/json"}})
		}
		if err == nil {
			_, err = part.Write(config)
		}
		if err == nil {
			err = form.Close()
		}
		pipe.CloseWithError(err)
	}()
	defer body.Close()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, x.Tika+"/tika/config/text", body)
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", form.FormDataContentType())
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("%w : %v", errUnavailable, err)
	}
	defer res.Body.Close()
	// Tika pas encore relancé avec sa nouvelle configuration : sans les réglages.
	if res.StatusCode == http.StatusForbidden || res.StatusCode == http.StatusNotFound {
		log.Print("Tika refuse les réglages : relancez-le pour prendre en compte tika-config.json")
		return x.extractPlain(ctx, full)
	}
	// L'OCR ne sait pas lire les GIF animés : on garde alors ce qui se lit sans lui.
	if res.StatusCode == http.StatusUnprocessableEntity && settings.OCR && strings.EqualFold(path.Ext(full), ".gif") {
		settings.OCR = false
		return x.extract(ctx, full, settings)
	}
	return readText(res)
}

func (x *Indexer) extractPlain(ctx context.Context, full string) (string, error) {
	f, err := os.Open(full)
	if err != nil {
		return "", err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", err
	}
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
	return readText(res)
}

func readText(res *http.Response) (string, error) {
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
