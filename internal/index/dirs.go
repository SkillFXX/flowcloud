package index

import (
	"context"
	"os"
)

// EnsureDirs crée les dossiers des espaces encore vides dans l'index (compte antérieur à la
// photothèque, par exemple). Un espace déjà indexé dont le dossier manque n'est pas recréé :
// c'est peut-être un disque non monté.
func (x *Indexer) EnsureDirs(ctx context.Context) error {
	rows, err := x.DB.Query(ctx, `SELECT kind, dir FROM spaces s
		WHERE NOT EXISTS (SELECT 1 FROM media m WHERE m.space_id = s.id)
		AND NOT EXISTS (SELECT 1 FROM index_files i WHERE i.space_id = s.id)`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var kind, dir string
		if err := rows.Scan(&kind, &dir); err != nil {
			return err
		}
		if err := os.MkdirAll(x.Store.SpaceRoot(kind, dir), 0o750); err != nil {
			return err
		}
	}
	return rows.Err()
}
