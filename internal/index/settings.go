package index

import (
	"context"
	"runtime"

	"flowcloud/internal/media"
)

// Settings règle le traitement en arrière-plan ; l'administrateur les modifie à chaud.
type Settings struct {
	Workers   int  `json:"workers"`   // photos et vidéos traitées en même temps
	Threads   int  `json:"threads"`   // cœurs par tâche
	Transcode bool `json:"transcode"` // convertir les vidéos illisibles par le navigateur
	Content   bool `json:"content"`   // lire le contenu des documents (texte et OCR)
}

// LoadSettings lit les réglages et applique le nombre de cœurs aux outils.
func (x *Indexer) LoadSettings(ctx context.Context) (Settings, error) {
	var s Settings
	err := x.DB.QueryRow(ctx, `SELECT workers, threads, transcode, content FROM settings`).
		Scan(&s.Workers, &s.Threads, &s.Transcode, &s.Content)
	if s.Threads == 0 {
		s.Threads = max(1, runtime.NumCPU()/2)
	}
	media.Threads.Store(int32(s.Threads))
	return s, err
}
