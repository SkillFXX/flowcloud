// Reprise des anciennes photothèques : FlowCloud n'en a plus, leurs photos rejoignent « Mes fichiers ».
package index

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path"
	"path/filepath"

	"github.com/jackc/pgx/v5"

	"flowcloud/internal/media"
	"flowcloud/internal/storage"
)

// library est une ancienne photothèque : « Mes photos » ou une galerie.
type library struct {
	ID      int64
	Name    string
	Dir     string
	Gallery bool
	Owner   *int64
	Known   bool // des photos y étaient connues : un dossier absent est anormal
	Trash   bool
}

// MoveLibraries déplace « Mes photos » dans le dossier Photos de chaque personne, et ses galeries dans
// des sous-dossiers. Les accès aux galeries deviennent des partages, leur corbeille suit. Sans effet
// quand tout est déjà repris ; un compte en échec n'est pas modifié et sera repris au prochain démarrage.
func (x *Indexer) MoveLibraries(ctx context.Context) error {
	var left bool
	if err := x.DB.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM spaces WHERE kind = 'photos')`).Scan(&left); err != nil {
		return err
	}
	if left {
		// Une installation très ancienne n'a pas encore toutes ces tables.
		if _, err := x.DB.Exec(ctx, `ALTER TABLE spaces ADD COLUMN IF NOT EXISTS gallery boolean NOT NULL DEFAULT false;
			CREATE TABLE IF NOT EXISTS media (space_id bigint);
			CREATE TABLE IF NOT EXISTS gallery_shares (space_id bigint, user_id bigint, group_id bigint, can_write boolean)`); err != nil {
			return err
		}
		rows, err := x.DB.Query(ctx, `SELECT s.id, s.name, s.dir, s.gallery OR s.owner_id IS NULL,
				coalesce(s.owner_id,
					(SELECT user_id FROM members WHERE space_id = s.id ORDER BY role = 'manager' DESC, user_id LIMIT 1),
					(SELECT id FROM users WHERE is_admin ORDER BY id LIMIT 1)) AS owner,
				EXISTS (SELECT 1 FROM media WHERE space_id = s.id), EXISTS (SELECT 1 FROM trash WHERE space_id = s.id)
			FROM spaces s WHERE s.kind = 'photos' ORDER BY owner, 4, s.id`)
		if err != nil {
			return err
		}
		all, err := pgx.CollectRows(rows, pgx.RowToStructByPos[library])
		if err != nil {
			return err
		}
		byOwner := map[int64][]library{}
		for _, l := range all {
			if l.Owner != nil {
				byOwner[*l.Owner] = append(byOwner[*l.Owner], l)
			}
		}
		var errs []error
		for owner, list := range byOwner {
			if err := x.moveOwner(ctx, owner, list); err != nil {
				errs = append(errs, fmt.Errorf("photos du compte %d : %w", owner, err))
			}
		}
		if err := errors.Join(errs...); err != nil {
			return err
		}
		if err := x.DB.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM spaces WHERE kind = 'photos')`).Scan(&left); err != nil || left {
			return err
		}
	}
	x.Store.RemoveLibraries()
	_, err := x.DB.Exec(ctx, `DROP TABLE IF EXISTS album_items, albums, media, gallery_shares;
		ALTER TABLE spaces DROP COLUMN IF EXISTS gallery`)
	return err
}

// moveOwner reprend les photothèques d'une personne, toutes ou aucune.
func (x *Indexer) moveOwner(ctx context.Context, owner int64, list []library) (err error) {
	type rename struct{ from, to string }
	var done []rename
	created := ""
	defer func() {
		if err == nil {
			return
		}
		for i := len(done) - 1; i >= 0; i-- {
			if back := os.Rename(done[i].to, done[i].from); back != nil {
				log.Printf("photos : %q n'a pas pu être remis en place : %v", done[i].to, back)
			}
		}
		if created != "" {
			os.Remove(created)
		}
	}()
	var empty []string
	err = pgx.BeginFunc(ctx, x.DB, func(tx pgx.Tx) error {
		var files int64
		var dir string
		if err := tx.QueryRow(ctx, `SELECT id, dir FROM spaces WHERE kind = 'files' AND owner_id = $1 ORDER BY id LIMIT 1`,
			owner).Scan(&files, &dir); err != nil {
			return err
		}
		root := x.Store.SpaceRoot(dir)
		if _, err := os.Stat(root); err != nil { // disque non monté ?
			return err
		}
		base := "" // dossier Photos, créé au premier besoin
		for _, l := range list {
			src := x.Store.LibraryRoot(l.Dir)
			full, err := hasFiles(src)
			if errors.Is(err, fs.ErrNotExist) && !l.Known {
				err = nil
			}
			if err != nil {
				return err
			}
			if !full {
				empty = append(empty, src)
			}
			if !full && !l.Trash {
				continue
			}
			target := base
			switch {
			case base == "" && !l.Gallery && full:
				if base, err = x.Store.Place(src, filepath.Join(root, "Photos")); err != nil {
					return err
				}
				target = base
				done = append(done, rename{src, target})
			case base == "":
				if base, err = x.Store.MkdirFree(filepath.Join(root, "Photos")); err != nil {
					return err
				}
				created, target = base, base
			}
			if l.Gallery {
				name := l.Name
				if !storage.ValidName(name) {
					name = l.Dir
				}
				target = filepath.Join(base, name)
				if full {
					if target, err = x.Store.Place(src, target); err != nil {
						return err
					}
					done = append(done, rename{src, target})
				}
			}
			rel, err := filepath.Rel(root, target)
			if err != nil {
				return err
			}
			if full {
				if err := x.indexMoved(ctx, tx, files, target, rel); err != nil {
					return err
				}
				info, err := os.Lstat(target)
				if err != nil {
					return err
				}
				if _, err := tx.Exec(ctx, `INSERT INTO shares (space_id, path, is_dir, inode, created_by, target_user, target_group, can_write)
					SELECT $2, $3, true, $4, $5, user_id, group_id, can_write FROM gallery_shares WHERE space_id = $1`,
					l.ID, files, rel, storage.Inode(info), owner); err != nil {
					return err
				}
			}
			for _, q := range []string{
				`UPDATE trash SET space_id = $2, original_path = $3 || '/' || original_path WHERE space_id = $1`,
				`UPDATE activity SET space_id = $2, path = $3 || '/' || path WHERE space_id = $1`,
			} {
				if _, err := tx.Exec(ctx, q, l.ID, files, rel); err != nil {
					return err
				}
			}
		}
		for _, l := range list {
			if _, err := tx.Exec(ctx, `DELETE FROM spaces WHERE id = $1`, l.ID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, r := range done {
		log.Printf("photos : %q déplacé vers %q", r.from, r.to)
	}
	for _, dir := range empty {
		os.RemoveAll(dir) // vérifié plus haut : que des dossiers vides
	}
	for _, l := range list {
		os.RemoveAll(x.Store.CacheDir(l.ID)) // miniatures, sans objet
	}
	return nil
}

// indexMoved inscrit d'avance les photos dans l'index sans analyse : l'OCR d'une photothèque entière
// occuperait le serveur pendant des jours. Elles restent cherchables par leur nom.
func (x *Indexer) indexMoved(ctx context.Context, tx pgx.Tx, space int64, full, rel string) error {
	found, err := walk(full)
	if err != nil {
		return err
	}
	for p, id := range found {
		if _, ok := media.Kind(p); id.dir || !ok {
			continue // le rescan s'en charge
		}
		if _, err := tx.Exec(ctx, `INSERT INTO index_files (space_id, path, is_dir, inode, size, mtime, status)
			VALUES ($1, $2, false, $3, $4, $5, 'skipped') ON CONFLICT DO NOTHING`,
			space, path.Join(rel, p), id.inode, id.size, id.mtime); err != nil {
			return err
		}
	}
	return nil
}

// hasFiles : le dossier contient-il autre chose que des dossiers ?
func hasFiles(root string) (found bool, err error) {
	err = filepath.WalkDir(root, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			found = true
			return fs.SkipAll
		}
		return nil
	})
	return
}
