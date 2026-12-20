// Photothèques : même principe que la recherche, le disque fait foi.
package index

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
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
			taken := time.Unix(0, id.mtime)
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
	// Miniatures devenues inutiles.
	cached, _ := os.ReadDir(x.Store.CacheDir(space))
	for _, f := range cached {
		if key, _, _ := strings.Cut(f.Name(), "."); !keep[key] {
			os.Remove(filepath.Join(x.Store.CacheDir(space), f.Name()))
		}
	}
	return nil
}

// ProcessNext traite une photo ou une vidéo en attente. Les miniatures passent avant les
// conversions vidéo, qui sont longues.
func (x *Indexer) ProcessNext(ctx context.Context) (more bool, err error) {
	var rowID, space, inode, size, mtime int64
	var p, dir, status string
	var video bool
	err = x.DB.QueryRow(ctx, `SELECT m.id, m.space_id, m.path, s.dir, m.inode, m.size, m.mtime, m.video, m.status
		FROM media m JOIN spaces s ON s.id = m.space_id WHERE m.status IN ('pending', 'transcode')
		ORDER BY m.status, m.taken DESC LIMIT 1`).
		Scan(&rowID, &space, &p, &dir, &inode, &size, &mtime, &video, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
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
			return false, ctx.Err()
		}
		if err != nil {
			log.Printf("conversion de %q : %v", p, err)
		}
		_, err = x.DB.Exec(ctx, `UPDATE media SET status = 'done' WHERE id = $1`, rowID)
		return true, err
	}

	var info media.Info
	if err == nil {
		info, err = media.Read(ctx, full)
	}
	if err == nil {
		err = media.Thumbnails(ctx, full, video, cache("s.webp"), cache("l.webp"))
	}
	if ctx.Err() != nil {
		return false, ctx.Err()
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
		lat = $6, lon = $7, duration = $8, camera = $9 WHERE id = $1`,
		rowID, next, taken, info.Width, info.Height, info.Lat, info.Lon, info.Duration, info.Camera)
	return true, err
}

func (x *Indexer) processLoop(ctx context.Context) {
	for {
		more, err := x.ProcessNext(ctx)
		wait := time.Duration(0)
		if err != nil && ctx.Err() == nil {
			log.Print("photos : ", err)
			wait = 30 * time.Second
		} else if !more {
			wait = 2 * time.Second
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}
