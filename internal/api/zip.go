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
	name := filepath.Base(dir)
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name + ".zip"}))
	w.Header().Set("Cache-Control", "private, no-cache")
	if r.Method == http.MethodHead {
		return nil
	}
	z := zip.NewWriter(w)
	err := filepath.WalkDir(dir, func(full string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := r.Context().Err(); err != nil {
			return err
		}
		if full == dir {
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
		h.Name = filepath.ToSlash(filepath.Join(name, rel))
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
