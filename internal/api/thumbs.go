// Vignettes de l'explorateur, fabriquées à la demande, et occupation du disque.
package api

import (
	"context"
	"net/http"
	"os"
	"path"
	"strings"
	"sync"
	"syscall"
	"time"

	"flowcloud/internal/index"
	"flowcloud/internal/media"
	"flowcloud/internal/storage"
)

// Peu de fabrications à la fois : un dossier de photos ne doit pas saturer la machine.
var thumbSlots = make(chan struct{}, 3)

func (s *Server) fileThumb(w http.ResponseWriter, r *http.Request, u user) error {
	l, err := s.resolve(r, u, r.URL.Query().Get("path"), false)
	if err != nil {
		return err
	}
	info, err := os.Lstat(l.Full)
	if err != nil || !info.Mode().IsRegular() {
		return storage.ErrNotFound
	}
	video, ok := media.Kind(info.Name())
	if !ok && !strings.EqualFold(path.Ext(info.Name()), ".pdf") {
		return storage.ErrNotFound
	}
	if info.Size() > 200<<20 && !video {
		return storage.ErrNotFound
	}
	dst := index.CacheFile(s.Store, l.Space, storage.Inode(info), info.Size(), info.ModTime().UnixNano(), "t.webp")
	if _, err := os.Stat(dst); err != nil {
		select {
		case thumbSlots <- struct{}{}:
		case <-r.Context().Done():
			return nil
		}
		defer func() { <-thumbSlots }()
		if err := os.MkdirAll(s.Store.CacheDir(l.Space), 0o750); err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		if err := media.Thumbnail(ctx, l.Full, video, dst); err != nil {
			// Fichier illisible : un marqueur vide évite de réessayer à chaque affichage.
			if err := os.WriteFile(dst, nil, 0o640); err != nil {
				return err
			}
		}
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
