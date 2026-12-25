package index

import "context"

// Settings règle le traitement en arrière-plan ; l'administrateur les modifie à chaud.
type Settings struct {
	Content bool `json:"content"` // lire le contenu des documents
	// OCR : texte des images et des PDF numérisés, par Tika et Tesseract.
	OCR         bool   `json:"ocr"`
	Languages   string `json:"languages"` // codes Tesseract joints par « + »
	Documents   int    `json:"documents"` // documents analysés en même temps, un cœur chacun
	UpdateCheck bool   `json:"updateCheck"`
}

// OCRLanguages : les langues fournies avec l'image de Tika.
var OCRLanguages = []string{"fra", "eng", "deu", "spa", "ita", "jpn"}

func (x *Indexer) LoadSettings(ctx context.Context) (Settings, error) {
	var s Settings
	err := x.DB.QueryRow(ctx, `SELECT content, ocr, languages, documents, update_check FROM settings`).
		Scan(&s.Content, &s.OCR, &s.Languages, &s.Documents, &s.UpdateCheck)
	return s, err
}
