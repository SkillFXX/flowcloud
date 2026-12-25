package index

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"flowcloud/internal/storage"
)

// CacheFile est le chemin d'une vignette. La clé suit le contenu : un renommage la garde.
func CacheFile(store *storage.Store, space, inode, size, mtime int64) string {
	return filepath.Join(store.CacheDir(space), fmt.Sprintf("%d-%d-%d.t.webp", inode, size, mtime))
}

// cleanCache retire les vignettes dont le fichier d'origine n'existe plus sous cette forme.
func (x *Indexer) cleanCache(space int64, keep map[string]bool) {
	cached, _ := os.ReadDir(x.Store.CacheDir(space))
	for _, f := range cached {
		if key, _, _ := strings.Cut(f.Name(), "."); !keep[key] {
			os.Remove(filepath.Join(x.Store.CacheDir(space), f.Name()))
		}
	}
}
