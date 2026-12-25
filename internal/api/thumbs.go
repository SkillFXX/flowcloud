// Vignettes de l'explorateur, fabriquées à la demande, et occupation du disque.
package api

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"path"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"

	"flowcloud/internal/index"
	"flowcloud/internal/media"
	"flowcloud/internal/office"
	"flowcloud/internal/storage"
)

// Peu de fabrications à la fois : un dossier d'images ne doit pas saturer la machine.
var thumbSlots = make(chan struct{}, 3)

// Les documents ont leurs propres places : OnlyOffice est plus lent et ne doit pas retarder les images.
var officeSlots = make(chan struct{}, 2)

var officeThumbs = map[string]bool{"docx": true, "doc": true, "odt": true, "rtf": true, "xlsx": true, "xls": true, "ods": true, "csv": true,
	"pptx": true, "ppt": true, "odp": true}

func (s *Server) fileThumb(w http.ResponseWriter, r *http.Request, u user) error {
	l, err := s.resolve(r, u, r.URL.Query().Get("path"), false)
	if err != nil {
		return err
	}
	info, err := os.Lstat(l.Full)
	if err != nil || !info.Mode().IsRegular() {
		return storage.ErrNotFound
	}
	dst, err := s.makeThumb(r.Context(), l, info)
	if err != nil {
		if !errors.Is(err, storage.ErrNotFound) && r.Context().Err() == nil {
			log.Printf("vignette de %q : %v", l.Path, err)
		}
		return storage.ErrNotFound
	}
	f, err := os.Open(dst)
	if err != nil {
		return err
	}
	defer f.Close()
	if st, err := f.Stat(); err != nil || st.Size() == 0 {
		return storage.ErrNotFound
	}
	w.Header().Set("Content-Type", "image/webp")
	w.Header().Set("Cache-Control", "private, max-age=86400")
	http.ServeContent(w, r, "", time.Time{}, f)
	return nil
}

// makeThumb rend le chemin de la vignette, fabriquée si elle manque ; un fichier vide marque un fichier
// illisible. wait permet d'abandonner tant que la fabrication n'a pas commencé.
func (s *Server) makeThumb(wait context.Context, l location, info os.FileInfo) (string, error) {
	video, ok := media.Kind(info.Name())
	ext := strings.ToLower(strings.TrimPrefix(path.Ext(info.Name()), "."))
	document := officeThumbs[ext]
	if !ok && !document && ext != "pdf" {
		return "", storage.ErrNotFound
	}
	if info.Size() > 200<<20 && !video {
		return "", storage.ErrNotFound
	}
	dst := index.CacheFile(s.Store, l.Space, storage.Inode(info), info.Size(), info.ModTime().UnixNano())
	if _, err := os.Stat(dst); err == nil {
		return dst, nil
	}
	slots := thumbSlots
	if document {
		// Sans OnlyOffice, l'icône suffit ; aucun marqueur, il peut revenir.
		if on, _, err := s.choices(wait); err != nil || !on || s.officeState(wait) != stateOK {
			return "", storage.ErrNotFound
		}
		slots = officeSlots
	}
	// Demandée deux fois en même temps (à l'écran et à l'avance), une vignette n'est faite qu'une fois.
	v, _ := s.thumbs.LoadOrStore(dst, &sync.Mutex{})
	busy := v.(*sync.Mutex)
	busy.Lock()
	defer func() {
		s.thumbs.Delete(dst)
		busy.Unlock()
	}()
	if _, err := os.Stat(dst); err == nil {
		return dst, nil
	}
	select {
	case slots <- struct{}{}:
	case <-wait.Done():
		return "", wait.Err()
	}
	defer func() { <-slots }()
	if err := os.MkdirAll(s.Store.CacheDir(l.Space), 0o750); err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	src := l.Full
	if document {
		var err error
		if src, err = s.officeImage(ctx, l, info, ext); errors.Is(err, office.ErrDocument) {
			src = "" // illisible : marqueur ci-dessous
		} else if err != nil {
			return "", err
		}
		defer os.Remove(src)
	}
	if src == "" || media.Thumbnail(ctx, src, video, dst) != nil {
		// Fichier illisible : un marqueur vide évite de réessayer à chaque affichage.
		if err := os.WriteFile(dst, nil, 0o640); err != nil {
			return "", err
		}
	}
	return dst, nil
}

// ThumbLoop prépare à l'avance les vignettes des documents, plus lentes que celles des images. Un seul
// document à la fois : l'autre place d'OnlyOffice reste à ce que l'on regarde.
func (s *Server) ThumbLoop(ctx context.Context) {
	failed := map[string]time.Time{} // échecs, à ne pas retenter avant une heure
	pause := time.Minute
	for {
		wait := 20 * time.Second
		if err := s.prepareThumbs(ctx, failed); err != nil && ctx.Err() == nil {
			log.Print("préparation des vignettes : ", err)
			wait, pause = pause, min(2*pause, 30*time.Minute)
		} else {
			pause = time.Minute
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

// prepareThumbs fait les vignettes manquantes, les documents récents d'abord. Une erreur vient d'une panne
// (trois échecs de suite), pas d'un document.
func (s *Server) prepareThumbs(ctx context.Context, failed map[string]time.Time) error {
	if on, _, err := s.choices(ctx); err != nil || !on || s.officeState(ctx) != stateOK {
		return err
	}
	var exts []string
	for ext := range officeThumbs {
		exts = append(exts, ext)
	}
	// Un document en cours d'édition est enregistré souvent : on attend qu'il se pose.
	rows, err := s.DB.Query(ctx, `SELECT i.space_id, sp.dir, i.path, i.inode, i.size, i.mtime FROM index_files i
		JOIN spaces sp ON sp.id = i.space_id
		WHERE NOT i.is_dir AND i.size > 0 AND lower(substring(i.path from '[^.]*$')) = ANY($1) AND i.mtime < $2
		ORDER BY i.mtime DESC`, exts, time.Now().Add(-15*time.Second).UnixNano())
	if err != nil {
		return err
	}
	type file struct {
		Space              int64
		Dir, Path          string
		Inode, Size, Mtime int64
	}
	files, err := pgx.CollectRows(rows, pgx.RowToStructByPos[file])
	if err != nil {
		return err
	}
	for key, at := range failed {
		if time.Since(at) > time.Hour {
			delete(failed, key)
		}
	}
	row := 0
	for _, f := range files {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		dst := index.CacheFile(s.Store, f.Space, f.Inode, f.Size, f.Mtime)
		if _, retry := failed[dst]; retry {
			continue
		}
		if _, err := os.Stat(dst); err == nil {
			continue
		}
		full, err := storage.Resolve(s.Store.SpaceRoot(f.Dir), f.Path)
		if err != nil {
			continue
		}
		info, err := os.Lstat(full)
		if err != nil || !info.Mode().IsRegular() || storage.Inode(info) != f.Inode || info.Size() != f.Size || info.ModTime().UnixNano() != f.Mtime {
			continue // changé depuis : il repassera
		}
		_, err = s.makeThumb(ctx, location{Space: f.Space, Path: f.Path, Full: full}, info)
		if err == nil {
			row = 0
			continue
		}
		if errors.Is(err, storage.ErrNotFound) {
			if s.officeState(ctx) != stateOK {
				return nil // OnlyOffice vient de s'arrêter
			}
			continue // trop gros
		}
		failed[dst] = time.Now()
		if row++; row == 3 {
			clear(failed) // la panne passée, tout est à refaire
			return err
		}
	}
	return nil
}

// officeImage demande à OnlyOffice l'image de la première page, dans un fichier temporaire à supprimer.
func (s *Server) officeImage(ctx context.Context, l location, info os.FileInfo, ext string) (string, error) {
	conf := s.officeConfig(ctx)
	token, err := office.Sign(s.fileSecret(), map[string]any{"space": l.Space, "path": l.Path, "inode": storage.Inode(info),
		"exp": time.Now().Add(5 * time.Minute).Unix()})
	if err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(s.Store.UploadDir(), "thumb-*.png")
	if err != nil {
		return "", err
	}
	defer tmp.Close()
	source := strings.TrimRight(conf.PublicURL, "/") + "/api/onlyoffice/file?t=" + url.QueryEscape(token)
	key := fmt.Sprintf("v%d-%d-%d-%d", l.Space, storage.Inode(info), info.Size(), info.ModTime().UnixNano())
	if err := conf.FirstPage(ctx, source, ext, key, tmp); err != nil {
		os.Remove(tmp.Name())
		return "", err
	}
	return tmp.Name(), nil
}

func (s *Server) diskUsage(w http.ResponseWriter, r *http.Request, u user) error {
	used, err := s.cachedUsage(r.Context(), u.ID)
	if err != nil {
		return err
	}
	// Avec un quota, c'est lui qui intéresse la personne.
	var quota int64
	if err := s.DB.QueryRow(r.Context(), `SELECT quota FROM users WHERE id = $1`, u.ID).Scan(&quota); err != nil {
		return err
	}
	if quota > 0 {
		return writeJSON(w, http.StatusOK, map[string]uint64{"total": uint64(quota), "used": uint64(used)})
	}
	// Sans quota : ce que la personne occupe, sur ce qu'elle occupe plus la place libre du disque.
	var st syscall.Statfs_t
	if err := syscall.Statfs(s.Store.UploadDir(), &st); err != nil {
		return err
	}
	free := st.Bavail * uint64(st.Bsize)
	return writeJSON(w, http.StatusOK, map[string]uint64{"total": uint64(used) + free, "used": uint64(used)})
}

// Mesurer le disque parcourt tous les fichiers : le résultat est gardé quelques secondes.
var usageCache struct {
	sync.Mutex
	at   map[int64]time.Time
	used map[int64]int64
}

func (s *Server) cachedUsage(ctx context.Context, id int64) (int64, error) {
	c := &usageCache
	c.Lock()
	defer c.Unlock()
	if t, ok := c.at[id]; ok && time.Since(t) < 20*time.Second {
		return c.used[id], nil
	}
	used, err := s.usage(ctx, id)
	if err != nil {
		return 0, err
	}
	if c.at == nil {
		c.at, c.used = map[int64]time.Time{}, map[int64]int64{}
	}
	c.at[id], c.used[id] = time.Now(), used
	return used, nil
}
