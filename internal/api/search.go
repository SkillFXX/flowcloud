// Recherche dans les espaces de l'utilisateur et dans ce qu'on lui a partagé.
package api

import (
	"net/http"
	"os"
	"path"
	"strconv"
	"strings"
	"unicode"

	"flowcloud/internal/storage"
)

type result struct {
	Space string `json:"space"` // "12" ou "p7" (partage reçu)
	Where string `json:"where"` // nom de l'espace ou du partage
	Path  string `json:"path"`  // relatif à Space
	Name  string `json:"name"`
	Dir   bool   `json:"dir"`
	// Snippet entoure les mots trouvés par les caractères U+0001 et U+0002.
	Snippet string `json:"snippet"`
}

// scope : une portion d'espace que l'utilisateur a le droit de voir.
type scope struct {
	space  int64
	prefix string // "" = tout l'espace
	id     string
	name   string
	root   string // dossier disque de l'espace
}

func (s *Server) scopes(r *http.Request, u user) ([]scope, error) {
	rows, err := s.DB.Query(r.Context(), `SELECT s.id, s.name, s.dir FROM spaces s
		JOIN members m ON m.space_id = s.id AND m.user_id = $1 WHERE s.kind = 'files'`, u.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []scope
	for rows.Next() {
		var id int64
		var name, dir string
		if err := rows.Scan(&id, &name, &dir); err != nil {
			return nil, err
		}
		out = append(out, scope{space: id, id: strconv.FormatInt(id, 10), name: name, root: s.Store.SpaceRoot("files", dir)})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	shares, err := s.shares(r.Context(), `WHERE `+receivedBy("$1")+` AND sp.kind = 'files'`, u.ID)
	if err != nil {
		return nil, err
	}
	for _, sh := range shares {
		if sh.State != "active" {
			continue
		}
		var dir string
		if err := s.DB.QueryRow(r.Context(), `SELECT dir FROM spaces WHERE id = $1`, sh.SpaceID).Scan(&dir); err != nil {
			return nil, err
		}
		out = append(out, scope{space: sh.SpaceID, prefix: sh.Path, id: "p" + strconv.FormatInt(sh.ID, 10),
			name: "Partagé par " + sh.CreatedBy, root: s.Store.SpaceRoot("files", dir)})
	}
	return out, nil
}

// prefixQuery cherche aussi les mots qui commencent par ceux saisis (« factu » trouve
// « facture »). Une recherche avec guillemets ou exclusion est laissée telle quelle.
func prefixQuery(q string) string {
	if strings.ContainsRune(q, '"') || strings.HasPrefix(q, "-") || strings.Contains(q, " -") {
		return ""
	}
	words := strings.FieldsFunc(q, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	for i, w := range words {
		words[i] = w + ":*"
	}
	return strings.Join(words, " & ")
}

const searchSQL = `WITH q AS (SELECT websearch_to_tsquery('fc_fr', $4) || to_tsquery('fc_fr', $5) AS query)
	SELECT path, is_dir, inode,
		CASE WHEN content <> '' AND tsv @@ query THEN ts_headline('fc_fr', left(content, 100000), query,
			E'StartSel=\x01, StopSel=\x02, MaxFragments=2, MaxWords=18, MinWords=8, FragmentDelimiter=" … "')
		ELSE '' END
	FROM index_files, q
	WHERE space_id = $1 AND ($2 = '' OR path = $2 OR starts_with(path, $2 || '/'))
		AND (tsv @@ query OR unaccent(lower(regexp_replace(path, '^.*/', ''))) LIKE unaccent(lower($3)))
	ORDER BY ts_rank(tsv, query) DESC, path LIMIT 50`

func (s *Server) search(w http.ResponseWriter, r *http.Request, u user) error {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	out := []result{}
	if len(q) < 2 || len(q) > 200 || strings.ContainsRune(q, 0) {
		return writeJSON(w, http.StatusOK, out)
	}
	like := "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(q) + "%"
	scopes, err := s.scopes(r, u)
	if err != nil {
		return err
	}
	// « in » restreint la recherche à un dossier (et ses sous-dossiers) d'un espace ou d'un partage reçu.
	in := r.URL.Query().Get("in")
	inPath, err := storage.Clean(r.URL.Query().Get("inpath"))
	if err != nil {
		return err
	}
	for _, sc := range scopes {
		from := sc.prefix
		if in != "" {
			if sc.id != in {
				continue
			}
			from = path.Join(sc.prefix, inPath)
			if from == "." {
				from = ""
			}
		}
		rows, err := s.DB.Query(r.Context(), searchSQL, sc.space, from, like, q, prefixQuery(q))
		if err != nil {
			return err
		}
		for rows.Next() {
			var p, snippet string
			var dir bool
			var inode int64
			if err := rows.Scan(&p, &dir, &inode, &snippet); err != nil {
				rows.Close()
				return err
			}
			// L'index peut avoir du retard : ne rien montrer d'un élément disparu ou remplacé.
			full, err := storage.Resolve(sc.root, p)
			if err != nil {
				continue
			}
			info, err := os.Lstat(full)
			if err != nil || storage.Inode(info) != inode {
				continue
			}
			rel := p
			if sc.prefix != "" {
				rel = strings.TrimPrefix(strings.TrimPrefix(p, sc.prefix), "/")
			}
			out = append(out, result{Space: sc.id, Where: sc.name, Path: rel, Name: path.Base(p), Dir: dir, Snippet: snippet})
		}
		if err := rows.Err(); err != nil {
			return err
		}
	}
	return writeJSON(w, http.StatusOK, out)
}

// searchStatus compte les fichiers des espaces de l'utilisateur encore à analyser.
func (s *Server) searchStatus(w http.ResponseWriter, r *http.Request, u user) error {
	var pending, failed int
	err := s.DB.QueryRow(r.Context(), `SELECT count(*) FILTER (WHERE status = 'pending'),
		count(*) FILTER (WHERE status = 'error') FROM index_files i
		JOIN members m ON m.space_id = i.space_id AND m.user_id = $1`, u.ID).Scan(&pending, &failed)
	if err != nil {
		return err
	}
	_, _, contentOn, err := s.choices(r.Context())
	if err != nil {
		return err
	}
	state := s.contentState(r.Context())
	if !contentOn || state == stateUnconfigured {
		pending, failed = 0, 0
	}
	return writeJSON(w, http.StatusOK, map[string]any{"pending": pending, "failed": failed,
		"down": contentOn && state == stateDown})
}

// rescan relance l'indexation et réessaie les analyses en échec.
func (s *Server) rescan(w http.ResponseWriter, r *http.Request, _ user) error {
	if _, err := s.DB.Exec(r.Context(), `UPDATE index_files SET status = 'pending' WHERE status = 'error'`); err != nil {
		return err
	}
	s.changed()
	w.WriteHeader(http.StatusAccepted)
	return nil
}
