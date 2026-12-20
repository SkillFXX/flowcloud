// Photothèques : même principe que la recherche, le disque fait foi.
package index

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"flowcloud/internal/media"
	"flowcloud/internal/storage"
)

// CacheFile est le chemin d'une miniature. La clé suit le contenu : un renommage la garde.
func CacheFile(store *storage.Store, space, inode, size, mtime int64, suffix string) string {
	return filepath.Join(store.CacheDir(space), fmt.Sprintf("%d-%d-%d.%s", inode, size, mtime, suffix))
}

func (x *Indexer) scanPhotos(ctx context.Context, space int64, root string) error {
	found, err := walk(root)
	if err != nil {
		return err
	}
	keep := map[string]bool{}
	for p, id := range found {
		if _, ok := media.Kind(p); id.dir || !ok {
			delete(found, p)
		} else {
			keep[fmt.Sprintf("%d-%d-%d", id.inode, id.size, id.mtime)] = true
		}
	}
	err = pgx.BeginFunc(ctx, x.DB, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT path, inode, size, mtime FROM media WHERE space_id = $1`, space)
		if err != nil {
			return err
		}
		stale := map[identity]string{}
		var gone []string
		var p string
		var id identity
		_, err = pgx.ForEachRow(rows, []any{&p, &id.inode, &id.size, &id.mtime}, func() error {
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
		if _, err := tx.Exec(ctx, `UPDATE media SET path = chr(1) || path WHERE space_id = $1 AND path = ANY($2)`,
			space, gone); err != nil {
			return err
		}
		for p, id := range found {
			if old, ok := stale[id]; ok {
				delete(stale, id)
				if _, err := tx.Exec(ctx, `UPDATE media SET path = $3 WHERE space_id = $1 AND path = chr(1) || $2`,
					space, old, p); err != nil {
					return err
				}
				continue
			}
			video, _ := media.Kind(p)
			// Date provisoire (heure locale), remplacée par celle des métadonnées.
			taken := provisionalDate(p, time.Unix(0, id.mtime))
			if _, err := tx.Exec(ctx, `INSERT INTO media (space_id, path, inode, size, mtime, video, taken)
				VALUES ($1, $2, $3, $4, $5, $6, $7)`,
				space, p, id.inode, id.size, id.mtime, video, taken); err != nil {
				return err
			}
		}
		_, err = tx.Exec(ctx, `DELETE FROM media WHERE space_id = $1 AND starts_with(path, chr(1))`, space)
		return err
	})
	if err != nil {
		return err
	}
	x.cleanCache(space, keep)
	return nil
}

// provisionalDate : un fichier rangé dans AAAA/MM apparaît d'emblée dans ce mois-là.
func provisionalDate(p string, modified time.Time) time.Time {
	if len(p) > 8 {
		if month, err := time.Parse("2006/01/", p[:8]); err == nil && month.Format("2006-01") != modified.Format("2006-01") {
			return month
		}
	}
	return modified
}

// cleanCache retire les miniatures dont le fichier d'origine n'existe plus sous cette forme.
func (x *Indexer) cleanCache(space int64, keep map[string]bool) {
	cached, _ := os.ReadDir(x.Store.CacheDir(space))
	for _, f := range cached {
		if key, _, _ := strings.Cut(f.Name(), "."); !keep[key] {
			os.Remove(filepath.Join(x.Store.CacheDir(space), f.Name()))
		}
	}
}

// ProcessNext traite une photo ou une vidéo en attente.
func (x *Indexer) ProcessNext(ctx context.Context) (more bool, err error) {
	rowID, err := x.nextMedia(ctx, true, nil)
	if rowID == 0 || err != nil {
		return false, err
	}
	return true, x.ProcessOne(ctx, rowID)
}

// nextMedia choisit le prochain élément hors de ceux en cours, 0 s'il n'y en a pas. Les
// miniatures passent avant les conversions vidéo, qui sont longues.
func (x *Indexer) nextMedia(ctx context.Context, transcode bool, busy []int64) (int64, error) {
	var rowID int64
	err := x.DB.QueryRow(ctx, `SELECT id FROM media WHERE (status = 'pending' OR (status = 'transcode' AND $1))
		AND NOT (id = ANY(coalesce($2, '{}'::bigint[]))) ORDER BY status, taken DESC LIMIT 1`, transcode, busy).Scan(&rowID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	return rowID, err
}

// ProcessOne traite un élément donné sans attendre son tour.
func (x *Indexer) ProcessOne(ctx context.Context, rowID int64) error {
	var space, inode, size, mtime int64
	var p, dir, status string
	var video bool
	err := x.DB.QueryRow(ctx, `SELECT m.space_id, m.path, s.dir, m.inode, m.size, m.mtime, m.video, m.status
		FROM media m JOIN spaces s ON s.id = m.space_id WHERE m.id = $1`, rowID).
		Scan(&space, &p, &dir, &inode, &size, &mtime, &video, &status)
	if err != nil {
		return err
	}
	full, err := storage.Resolve(x.Store.SpaceRoot("photos", dir), p)
	if err == nil {
		err = os.MkdirAll(x.Store.CacheDir(space), 0o750)
	}
	cache := func(suffix string) string { return CacheFile(x.Store, space, inode, size, mtime, suffix) }

	if status == "transcode" {
		if err == nil {
			err = media.Transcode(ctx, full, cache("mp4"))
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			log.Printf("conversion de %q : %v", p, err)
		}
		_, err = x.DB.Exec(ctx, `UPDATE media SET status = 'done' WHERE id = $1`, rowID)
		return err
	}

	// L'empreinte d'abord : même un fichier illisible doit pouvoir aller dans un album.
	var hash string
	if err == nil {
		hash, err = FileHash(full)
	}
	var info media.Info
	if err == nil {
		info, err = media.Read(ctx, full)
	}
	if err == nil {
		err = media.Thumbnails(ctx, full, video, cache("s.webp"), cache("l.webp"))
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	next := "done"
	if err != nil {
		log.Printf("traitement de %q : %v", p, err)
		next = "error"
	} else if video && !media.Playable(ctx, full) {
		next = "transcode"
	}
	if info.Taken.IsZero() {
		info.Taken = media.DateFromName(p)
	}
	var taken *time.Time
	if !info.Taken.IsZero() {
		taken = &info.Taken
	}
	_, err = x.DB.Exec(ctx, `UPDATE media SET status = $2, taken = coalesce($3, taken), width = $4, height = $5,
		lat = $6, lon = $7, duration = $8, camera = $9, hash = $10, description = $11 WHERE id = $1`,
		rowID, next, taken, info.Width, info.Height, info.Lat, info.Lon, info.Duration, info.Camera, hash, strings.ReplaceAll(strings.ToValidUTF8(info.Description, ""), "\x00", ""))
	return err
}

// FileHash est l'empreinte du contenu d'un fichier.
func FileHash(file string) (string, error) {
	f, err := os.Open(file)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// processLoop mène jusqu'à « workers » traitements de front.
func (x *Indexer) processLoop(ctx context.Context) {
	busy := map[int64]bool{}
	done := make(chan int64)
	for {
		settings, err := x.LoadSettings(ctx)
		for err == nil && len(busy) < settings.Workers {
			var rowID int64
			if rowID, err = x.nextMedia(ctx, settings.Transcode, slices.Collect(maps.Keys(busy))); rowID == 0 {
				break
			}
			busy[rowID] = true
			go func() {
				if err := x.ProcessOne(ctx, rowID); err != nil && ctx.Err() == nil {
					log.Print("photos : ", err)
					select { // ne pas reprendre aussitôt un élément qui échoue
					case <-ctx.Done():
					case <-time.After(30 * time.Second):
					}
				}
				select {
				case done <- rowID:
				case <-ctx.Done():
				}
			}()
		}
		if err != nil && ctx.Err() == nil {
			log.Print("photos : ", err)
		}
		select {
		case <-ctx.Done():
			return
		case rowID := <-done:
			delete(busy, rowID)
		case <-time.After(2 * time.Second):
		}
	}
}
