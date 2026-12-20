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
	Content   bool `json:"content"`   // lire le contenu des documents
	// OCR : texte des images et des PDF numérisés, par Tika et Tesseract.
	OCR         bool   `json:"ocr"`
	Languages   string `json:"languages"` // codes Tesseract joints par « + »
	Documents   int    `json:"documents"` // documents analysés en même temps, un cœur chacun
	UpdateCheck bool   `json:"updateCheck"`
}

// OCRLanguages : les langues fournies avec l'image de Tika.
var OCRLanguages = []string{"fra", "eng", "deu", "spa", "ita", "jpn"}

// LoadSettings lit les réglages et applique le nombre de cœurs aux outils.
func (x *Indexer) LoadSettings(ctx context.Context) (Settings, error) {
	var s Settings
	err := x.DB.QueryRow(ctx, `SELECT workers, threads, transcode, content, ocr, languages, documents, update_check
		FROM settings`).Scan(&s.Workers, &s.Threads, &s.Transcode, &s.Content, &s.OCR, &s.Languages, &s.Documents, &s.UpdateCheck)
	if s.Threads == 0 {
		s.Threads = max(1, runtime.NumCPU()/2)
	}
	media.Threads.Store(int32(s.Threads))
	return s, err
}
