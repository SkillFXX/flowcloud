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
	video, ok := media.Kind(info.Name())
	ext := strings.ToLower(strings.TrimPrefix(path.Ext(info.Name()), "."))
	document := officeThumbs[ext]
	if !ok && !document && ext != "pdf" {
		return storage.ErrNotFound
	}
	if info.Size() > 200<<20 && !video {
		return storage.ErrNotFound
	}
	dst := index.CacheFile(s.Store, l.Space, storage.Inode(info), info.Size(), info.ModTime().UnixNano())
	if _, err := os.Stat(dst); err != nil {
		slots := thumbSlots
		if document {
			// Sans OnlyOffice, l'icône suffit ; aucun marqueur, il peut revenir.
			if on, _, err := s.choices(r.Context()); err != nil || !on || s.officeState() != stateOK {
				return storage.ErrNotFound
			}
			slots = officeSlots
		}
		select {
		case slots <- struct{}{}:
		case <-r.Context().Done():
			return nil
		}
		defer func() { <-slots }()
		if err := os.MkdirAll(s.Store.CacheDir(l.Space), 0o750); err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		src := l.Full
		if document {
			if src, err = s.officeImage(ctx, l, info, ext); errors.Is(err, office.ErrDocument) {
				src = "" // illisible : marqueur ci-dessous
			} else if err != nil {
				log.Printf("vignette de %q : %v", l.Path, err)
				return storage.ErrNotFound
			}
			defer os.Remove(src)
		}
		if src == "" || media.Thumbnail(ctx, src, video, dst) != nil {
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

// officeImage demande à OnlyOffice l'image de la première page, dans un fichier temporaire à supprimer.
func (s *Server) officeImage(ctx context.Context, l location, info os.FileInfo, ext string) (string, error) {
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
	source := strings.TrimRight(s.Office.PublicURL, "/") + "/api/onlyoffice/file?t=" + url.QueryEscape(token)
	key := fmt.Sprintf("v%d-%d-%d-%d", l.Space, storage.Inode(info), info.Size(), info.ModTime().UnixNano())
	if err := s.Office.FirstPage(ctx, source, ext, key, tmp); err != nil {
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
