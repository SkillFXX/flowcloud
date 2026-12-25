// Recherche par le sens : le service d'IA traduit chaque passage de document en vecteur, et la recherche
// compare celui de la question à tous les autres. À l'échelle d'une famille, un parcours complet suffit :
// pas d'extension PostgreSQL à installer.
package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"os"
	"path"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"

	"flowcloud/internal/storage"
)

const (
	chunkRunes    = 1200
	chunkOverlap  = 150
	maxChunks     = 60 // par document : le début d'un très long document suffit à le retrouver
	embedBatch    = 16
	embedDims     = 768 // demandé aux modèles qui savent réduire leurs vecteurs
	meaningMax    = 15
	meaningSpread = 0.15 // écart accepté avec le meilleur résultat
)

func (s *Server) meaningOn(ctx context.Context) bool {
	c := s.aiConfig(ctx)
	_, contentOn, err := s.choices(ctx)
	return err == nil && contentOn && c.On && c.Search && c.URL != "" && c.EmbedModel != ""
}

type chunk struct {
	start int
	text  string
}

// splitText découpe un texte en passages qui se chevauchent, de préférence entre deux mots.
func splitText(text string) []chunk {
	r := []rune(text)
	var out []chunk
	for start := 0; start < len(r) && len(out) < maxChunks; {
		end := min(start+chunkRunes, len(r))
		if end < len(r) {
			for i := end; i > end-chunkOverlap; i-- {
				if unicode.IsSpace(r[i]) {
					end = i
					break
				}
			}
		}
		if t := strings.TrimSpace(string(r[start:end])); t != "" {
			out = append(out, chunk{start, t})
		}
		if end == len(r) {
			break
		}
		start = end - chunkOverlap
	}
	return out
}

// embedError : refus du service, avec son code HTTP.
type embedError struct {
	code int
	msg  string
}

func (e embedError) Error() string {
	return fmt.Sprintf("le service d'IA a refusé (%d)%s", e.code, e.msg)
}

// embed demande les vecteurs de quelques textes.
func (c aiConfig) embed(ctx context.Context, texts []string) ([][]byte, error) {
	in := map[string]any{"model": c.EmbedModel, "input": texts}
	if strings.Contains(c.EmbedModel, "text-embedding-3") || strings.Contains(c.EmbedModel, "gemini-embedding") {
		in["dimensions"] = embedDims
	}
	body, err := json.Marshal(in)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL+"/embeddings", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.Key != "" {
		req.Header.Set("Authorization", "Bearer "+c.Key)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 32<<20))
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		return nil, embedError{res.StatusCode, upstreamReason(raw)}
	}
	var out struct {
		Data []struct {
			Index     int
			Embedding []float64
		}
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	vecs := make([][]byte, len(texts))
	for _, d := range out.Data {
		if d.Index >= 0 && d.Index < len(vecs) {
			vecs[d.Index] = quantize(d.Embedding)
		}
	}
	for _, v := range vecs {
		if len(v) == 0 {
			return nil, errors.New("réponse inattendue du service d'IA")
		}
	}
	return vecs, nil
}

// quantize ramène chaque dimension à un octet signé : la direction du vecteur suffit pour comparer.
func quantize(v []float64) []byte {
	top := 0.0
	for _, x := range v {
		top = max(top, math.Abs(x))
	}
	if top == 0 {
		return nil
	}
	out := make([]byte, len(v))
	for i, x := range v {
		out[i] = byte(int8(math.Round(x / top * 127)))
	}
	return out
}

// similarity : cosinus de l'angle entre deux vecteurs.
func similarity(a, b []byte) float64 {
	if len(a) != len(b) {
		return -1
	}
	var dot, na, nb int64
	for i := range a {
		x, y := int64(int8(a[i])), int64(int8(b[i]))
		dot += x * y
		na += x * x
		nb += y * y
	}
	if na == 0 || nb == 0 {
		return -1
	}
	return float64(dot) / math.Sqrt(float64(na)*float64(nb))
}

// EmbedLoop prépare les documents pour la recherche par le sens, un à la fois, tant que le module est actif.
func (s *Server) EmbedLoop(ctx context.Context) {
	pause := time.Minute
	for {
		wait := 15 * time.Second
		if s.meaningOn(ctx) {
			more, err := s.embedNext(ctx)
			switch {
			case err != nil && ctx.Err() == nil:
				log.Print("recherche par le sens : ", err)
				wait, pause = pause, min(2*pause, 30*time.Minute) // panne ou limite atteinte
			case more:
				wait, pause = 50*time.Millisecond, time.Minute
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

// embedNext traite un document ; faux s'il n'en reste pas.
func (s *Server) embedNext(ctx context.Context) (bool, error) {
	c := s.aiConfig(ctx)
	var space, inode, size, mtime int64
	var p, content string
	err := s.DB.QueryRow(ctx, `SELECT space_id, path, inode, size, mtime, content FROM index_files
		WHERE status = 'done' AND content <> '' AND embedded <> $1 LIMIT 1`, c.EmbedModel).Scan(&space, &p, &inode, &size, &mtime, &content)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	chunks := splitText(content)
	var vecs [][]byte
	for i := 0; i < len(chunks); i += embedBatch {
		var texts []string
		for _, ch := range chunks[i:min(i+embedBatch, len(chunks))] {
			texts = append(texts, path.Base(p)+"\n"+ch.text) // le nom dit souvent de quoi il s'agit
		}
		got, err := c.embed(ctx, texts)
		var refused embedError
		if errors.As(err, &refused) && (refused.code == 400 || refused.code == 413 || refused.code == 422) {
			// Ce document, ou le réglage ? Un texte banal départage.
			if _, probe := c.embed(ctx, []string{"essai"}); probe != nil {
				return false, err
			}
			log.Printf("recherche par le sens : %q écarté : %v", p, err)
			chunks, vecs = nil, nil
			break
		}
		if err != nil {
			return false, err
		}
		vecs = append(vecs, got...)
	}
	return true, s.tx(ctx, func(tx pgx.Tx) error {
		// Modifié entre-temps : il repassera.
		tag, err := tx.Exec(ctx, `UPDATE index_files SET embedded = $6 WHERE space_id = $1 AND path = $2 AND inode = $3
			AND size = $4 AND mtime = $5 AND status = 'done' AND content = $7`, space, p, inode, size, mtime, c.EmbedModel, content)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM chunks WHERE space_id = $1 AND path = $2`, space, p); err != nil {
			return err
		}
		for i, v := range vecs {
			if _, err := tx.Exec(ctx, `INSERT INTO chunks VALUES ($1, $2, $3, $4, $5)`, space, p, i, chunks[i].start, v); err != nil {
				return err
			}
		}
		return nil
	})
}

// searchMeaning répond à une question par les documents dont un passage en est le plus proche.
func (s *Server) searchMeaning(ctx context.Context, q string, scopes []scope, kind string, exts []string, after, before int64) ([]result, error) {
	if !s.meaningOn(ctx) {
		return nil, fail(http.StatusNotFound, "la recherche par le sens n'est pas disponible")
	}
	c := s.aiConfig(ctx)
	qctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	vecs, err := c.embed(qctx, []string{q})
	if err != nil {
		var refused embedError
		if errors.As(err, &refused) {
			return nil, fail(http.StatusBadGateway, refused.Error())
		}
		return nil, fail(http.StatusBadGateway, "le service d'IA ne répond pas")
	}
	type hit struct {
		sc    int
		path  string
		start int
		score float64
	}
	var hits []hit
	for i, sc := range scopes {
		rows, err := s.DB.Query(ctx, `SELECT c.path, c.start, c.vec FROM chunks c JOIN index_files i USING (space_id, path)
			WHERE c.space_id = $1 AND ($2 = '' OR c.path = $2 OR starts_with(c.path, $2 || '/')) AND i.embedded = $3
			AND ($4 = '' OR lower(substring(c.path from '\.([^./]*)$')) = ANY($5::text[]))
			AND ($6::bigint = 0 OR i.mtime >= $6) AND ($7::bigint = 0 OR i.mtime < $7)`,
			sc.space, sc.from, c.EmbedModel, kind, exts, after, before)
		if err != nil {
			return nil, err
		}
		best := map[string]hit{}
		var h hit
		var vec []byte
		if _, err := pgx.ForEachRow(rows, []any{&h.path, &h.start, &vec}, func() error {
			h.sc, h.score = i, similarity(vecs[0], vec)
			if old, ok := best[h.path]; !ok || h.score > old.score {
				best[h.path] = h
			}
			return nil
		}); err != nil {
			return nil, err
		}
		for _, h := range best {
			hits = append(hits, h)
		}
	}
	sort.Slice(hits, func(i, j int) bool { return hits[i].score > hits[j].score })
	out := []result{}
	for _, h := range hits {
		if len(out) == meaningMax || h.score < hits[0].score-meaningSpread {
			break
		}
		sc := scopes[h.sc]
		var inode int64
		var snippet string
		var page int
		if err := s.DB.QueryRow(ctx, `SELECT inode, substr(content, $3 + 1, 260),
			CASE WHEN position(E'\f' in content) > 0 THEN 1 + length(left(content, $3 + 100)) - length(replace(left(content, $3 + 100), E'\f', '')) ELSE 0 END
			FROM index_files WHERE space_id = $1 AND path = $2`, sc.space, h.path, h.start).Scan(&inode, &snippet, &page); err != nil {
			continue // disparu entre-temps
		}
		// Comme pour l'autre recherche : rien d'un élément disparu ou remplacé.
		full, err := storage.Resolve(sc.root, h.path)
		if err != nil {
			continue
		}
		info, err := os.Lstat(full)
		if err != nil || storage.Inode(info) != inode {
			continue
		}
		rel, _ := sc.within(sc.space, h.path)
		out = append(out, result{Space: sc.id, Where: sc.name, Path: rel, Name: path.Base(h.path),
			Snippet: strings.Join(strings.Fields(snippet), " ") + " …", Page: page})
	}
	return out, nil
}
