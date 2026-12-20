package api

import (
	"archive/zip"
	"io"
	"io/fs"
	"log"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"

	"flowcloud/internal/storage"
)

// Formats déjà compressés : les recompresser ne ferait que ralentir.
var stored = map[string]bool{".jpg": true, ".jpeg": true, ".png": true, ".heic": true, ".webp": true, ".gif": true,
	".mp4": true, ".mov": true, ".mkv": true, ".mp3": true, ".zip": true, ".gz": true, ".7z": true,
	".docx": true, ".xlsx": true, ".pptx": true}

// serveZip envoie un dossier au fil de l'eau, sans fichier temporaire. Les liens
// symboliques sont ignorés.
func serveZip(w http.ResponseWriter, r *http.Request, dir string) error {
	return writeZip(w, r, filepath.Base(dir), []string{dir})
}

// zipSelection télécharge plusieurs éléments d'un même dossier en une archive.
func (s *Server) zipSelection(w http.ResponseWriter, r *http.Request, u user) error {
	q := r.URL.Query()
	var roots []string
	for _, name := range q["name"] {
		if !storage.ValidName(name) {
			return errBadInput
		}
		l, err := s.resolve(r, u, path.Join(q.Get("path"), name), false)
		if err != nil {
			return err
		}
		if _, err := os.Lstat(l.Full); err != nil {
			return storage.ErrNotFound
		}
		roots = append(roots, l.Full)
	}
	if len(roots) == 0 {
		return errBadInput
	}
	return writeZip(w, r, "Sélection", roots)
}

func writeZip(w http.ResponseWriter, r *http.Request, title string, roots []string) error {
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": title + ".zip"}))
	w.Header().Set("Cache-Control", "private, no-cache")
	if r.Method == http.MethodHead {
		return nil
	}
	z := zip.NewWriter(w)
	var err error
	walk := func(dir string) error {
		name := filepath.Base(dir)
		return filepath.WalkDir(dir, func(full string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if err := r.Context().Err(); err != nil {
				return err
			}
			// Dossier seul : pas d'entrée pour lui-même. Dans une sélection, il y figure, même vide.
			if full == dir && d.IsDir() && len(roots) == 1 {
				return nil
			}
			if !storage.ValidName(d.Name()) || (!d.IsDir() && !d.Type().IsRegular()) {
				if d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(dir, full)
			if err != nil {
				return err
			}
			h, err := zip.FileInfoHeader(info)
			if err != nil {
				return err
			}
			h.Name = filepath.ToSlash(filepath.Join(name, rel)) // rel vaut « . » pour un fichier seul
			if d.IsDir() {
				h.Name += "/"
			} else if !stored[strings.ToLower(path.Ext(d.Name()))] {
				h.Method = zip.Deflate
			}
			out, err := z.CreateHeader(h)
			if err != nil || d.IsDir() {
				return err
			}
			f, err := os.Open(full)
			if err != nil {
				return err
			}
			defer f.Close()
			_, err = io.Copy(out, f)
			return err
		})
	}
	for _, root := range roots {
		if err = walk(root); err != nil {
			break
		}
	}
	if err == nil {
		err = z.Close()
	}
	if err != nil {
		// L'envoi a commencé : couper la connexion pour que l'archive tronquée ne passe pas
		// pour complète.
		log.Print("zip : ", err)
		panic(http.ErrAbortHandler)
	}
	return nil
}
