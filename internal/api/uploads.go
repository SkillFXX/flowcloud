// Upload reprenable : sous-ensemble du protocole tus 1.0 (création, HEAD, PATCH).
package api

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"flowcloud/internal/auth"
	"flowcloud/internal/media"
	"flowcloud/internal/storage"
)

type upload struct {
	UserID int64  `json:"user"`
	Space  string `json:"space"` // espace ou partage reçu
	Path   string `json:"path"`  // destination, relative à Space
	Size   int64  `json:"size"`
}

func (s *Server) uploadFiles(id string) (data, info string) {
	base := filepath.Join(s.Store.UploadDir(), id)
	return base + ".part", base + ".json"
}

// createUpload attend Upload-Length et Upload-Metadata (filename, directory).
func (s *Server) createUpload(w http.ResponseWriter, r *http.Request, u user) error {
	size, err := strconv.ParseInt(r.Header.Get("Upload-Length"), 10, 64)
	if err != nil || size < 0 {
		return errBadInput
	}
	meta := map[string]string{}
	for _, pair := range strings.Split(r.Header.Get("Upload-Metadata"), ",") {
		k, v, _ := strings.Cut(strings.TrimSpace(pair), " ")
		b, err := base64.StdEncoding.DecodeString(v)
		if err != nil {
			return errBadInput
		}
		meta[k] = string(b)
	}
	if !storage.ValidName(meta["filename"]) {
		return errBadInput
	}
	dir, err := storage.Clean(meta["directory"])
	if err != nil {
		return err
	}
	target := path.Join(dir, meta["filename"])
	l, err := s.resolve(r, u, target, true)
	if err != nil {
		return err
	}
	if _, ok := media.Kind(meta["filename"]); l.Kind == "photos" && !ok {
		return fail(http.StatusBadRequest, "seules les photos et les vidéos vont dans une photothèque")
	}
	if err := s.checkQuota(r.Context(), l.Space, size); err != nil {
		return err
	}
	_, hash := auth.NewToken()
	id := hex.EncodeToString(hash[:16])
	data, info := s.uploadFiles(id)
	up := upload{u.ID, r.PathValue("space"), target, size}
	b, err := json.Marshal(up)
	if err != nil {
		return err
	}
	if err := os.WriteFile(info, b, 0o640); err != nil {
		return err
	}
	if err := os.WriteFile(data, nil, 0o640); err != nil {
		return err
	}
	if size == 0 {
		if err := s.finishUpload(r, u, id, up); err != nil {
			return err
		}
	}
	w.Header().Set("Tus-Resumable", "1.0.0")
	w.Header().Set("Location", "/api/uploads/"+id)
	w.WriteHeader(http.StatusCreated)
	return nil
}

func (s *Server) loadUpload(r *http.Request, u user) (string, upload, int64, error) {
	var up upload
	id := r.PathValue("id")
	if b, err := hex.DecodeString(id); err != nil || len(b) != 16 {
		return id, up, 0, storage.ErrNotFound
	}
	data, info := s.uploadFiles(id)
	b, err := os.ReadFile(info)
	if err != nil || json.Unmarshal(b, &up) != nil || up.UserID != u.ID {
		return id, up, 0, storage.ErrNotFound
	}
	st, err := os.Stat(data)
	if err != nil {
		return id, up, 0, storage.ErrNotFound
	}
	return id, up, st.Size(), nil
}

func (s *Server) uploadOffset(w http.ResponseWriter, r *http.Request, u user) error {
	_, up, offset, err := s.loadUpload(r, u)
	if err != nil {
		return err
	}
	w.Header().Set("Tus-Resumable", "1.0.0")
	w.Header().Set("Upload-Offset", strconv.FormatInt(offset, 10))
	w.Header().Set("Upload-Length", strconv.FormatInt(up.Size, 10))
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	return nil
}

func (s *Server) uploadChunk(w http.ResponseWriter, r *http.Request, u user) error {
	lock, _ := s.uploads.LoadOrStore(r.PathValue("id"), &sync.Mutex{})
	mu := lock.(*sync.Mutex)
	if !mu.TryLock() {
		return fail(http.StatusLocked, "envoi déjà en cours")
	}
	defer mu.Unlock()

	id, up, offset, err := s.loadUpload(r, u)
	if err != nil {
		return err
	}
	if r.Header.Get("Upload-Offset") != strconv.FormatInt(offset, 10) {
		return fail(http.StatusConflict, "position d'envoi incorrecte")
	}
	data, _ := s.uploadFiles(id)
	f, err := os.OpenFile(data, os.O_WRONLY|os.O_APPEND, 0o640)
	if err != nil {
		return err
	}
	n, copyErr := io.Copy(f, io.LimitReader(r.Body, up.Size-offset))
	if err := f.Close(); err != nil {
		return err
	}
	if copyErr != nil {
		return fail(http.StatusBadRequest, "envoi interrompu") // ce qui est écrit reste acquis
	}
	offset += n
	if offset == up.Size {
		if err := s.finishUpload(r, u, id, up); err != nil {
			return err
		}
	}
	w.Header().Set("Tus-Resumable", "1.0.0")
	w.Header().Set("Upload-Offset", strconv.FormatInt(offset, 10))
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func dateFolder(ctx context.Context, file, name string) string {
	info, err := media.Read(ctx, file)
	taken := info.Taken
	if err != nil || taken.IsZero() {
		taken = media.DateFromName(name)
	}
	if taken.IsZero() {
		taken = time.Now()
	}
	return taken.Format("2006/01")
}

// finishUpload revérifie les droits : ils ont pu changer pendant un long envoi.
func (s *Server) finishUpload(r *http.Request, u user, id string, up upload) error {
	r.SetPathValue("space", up.Space)
	data, info := s.uploadFiles(id)
	// Dans une photothèque, un envoi sans dossier est rangé par année et mois de prise de vue.
	if l, err := s.resolve(r, u, up.Path, true); err == nil && l.Kind == "photos" && !strings.Contains(up.Path, "/") {
		up.Path = path.Join(dateFolder(r.Context(), data, up.Path), up.Path)
	}
	s.tree.Lock()
	defer s.tree.Unlock()
	l, err := s.resolve(r, u, up.Path, true)
	if err != nil {
		return err
	}
	// Revérifié à la fin : d'autres envois ont pu remplir le quota entre-temps.
	if err := s.checkQuota(r.Context(), l.Space, up.Size); err != nil {
		if errors.Is(err, errQuota) {
			os.Remove(data)
			os.Remove(info)
		}
		return err
	}
	target := l.Full
	if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
		return err
	}
	final, err := s.Store.Place(data, target)
	if err != nil {
		return err
	}
	s.record(r.Context(), l.Space, path.Join(path.Dir(l.Path), filepath.Base(final)), u.ID, "uploaded", "")
	s.uploads.Delete(id)
	return os.Remove(info)
}
