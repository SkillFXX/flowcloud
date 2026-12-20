// Vignettes de l'explorateur, fabriquées à la demande, et occupation du disque.
package api

import (
	"context"
	"net/http"
	"os"
	"path"
	"strings"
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
	// Avec un quota, c'est lui qui intéresse la personne, pas le disque du serveur.
	var quota int64
	if err := s.DB.QueryRow(r.Context(), `SELECT quota FROM users WHERE id = $1`, u.ID).Scan(&quota); err != nil {
		return err
	}
	if quota > 0 {
		used, err := s.usage(r.Context(), u.ID)
		if err != nil {
			return err
		}
		return writeJSON(w, http.StatusOK, map[string]uint64{"total": uint64(quota), "used": uint64(used)})
	}
	var st syscall.Statfs_t
	if err := syscall.Statfs(s.Store.UploadDir(), &st); err != nil {
		return err
	}
	total := st.Blocks * uint64(st.Bsize)
	return writeJSON(w, http.StatusOK, map[string]uint64{"total": total, "used": total - st.Bavail*uint64(st.Bsize)})
}
