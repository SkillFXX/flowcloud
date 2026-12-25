package index

import (
	"context"
	"os"
)

// EnsureDirs crée les dossiers des espaces encore vides dans l'index. Un espace déjà indexé dont le
// dossier manque n'est pas recréé : c'est peut-être un disque non monté.
func (x *Indexer) EnsureDirs(ctx context.Context) error {
	rows, err := x.DB.Query(ctx, `SELECT dir FROM spaces s
		WHERE kind = 'files' AND NOT EXISTS (SELECT 1 FROM index_files i WHERE i.space_id = s.id)`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var dir string
		if err := rows.Scan(&dir); err != nil {
			return err
		}
		if err := os.MkdirAll(x.Store.SpaceRoot(dir), 0o750); err != nil {
			return err
		}
	}
	return rows.Err()
}
