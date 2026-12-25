// Recherche dans les espaces de l'utilisateur et dans ce qu'on lui a partagé.
package api

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"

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
	Page    int    `json:"page,omitempty"` // PDF : page du passage (recherche par le sens)
	// Near : le nom ressemble seulement à ce qui est cherché.
	Near     bool      `json:"near,omitempty"`
	Size     int64     `json:"size"`
	Modified time.Time `json:"modified"`
	score    float64
	full     string
}

// scope : une portion d'espace que l'utilisateur a le droit de voir.
type scope struct {
	space  int64
	prefix string // "" = tout l'espace
	id     string
	name   string
	root   string // dossier disque de l'espace
	write  bool
	from   string // dossier auquel la recherche se limite
}

// scopes : ses espaces d'abord, puis les partages reçus.
func (s *Server) scopes(ctx context.Context, userID int64) ([]scope, error) {
	rows, err := s.DB.Query(ctx, `SELECT s.id, s.name, s.dir, m.role <> 'viewer' FROM spaces s
		JOIN members m ON m.space_id = s.id AND m.user_id = $1 WHERE s.kind = 'files'`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []scope
	for rows.Next() {
		var id int64
		var name, dir string
		var write bool
		if err := rows.Scan(&id, &name, &dir, &write); err != nil {
			return nil, err
		}
		out = append(out, scope{space: id, id: strconv.FormatInt(id, 10), name: name, root: s.Store.SpaceRoot(dir), write: write})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	shares, err := s.shares(ctx, `WHERE `+receivedBy("$1"), userID)
	if err != nil {
		return nil, err
	}
	for _, sh := range shares {
		if sh.State != "active" {
			continue
		}
		var dir string
		if err := s.DB.QueryRow(ctx, `SELECT dir FROM spaces WHERE id = $1`, sh.SpaceID).Scan(&dir); err != nil {
			return nil, err
		}
		out = append(out, scope{space: sh.SpaceID, prefix: sh.Path, id: "p" + strconv.FormatInt(sh.ID, 10),
			name: "Partagé par " + sh.CreatedBy, root: s.Store.SpaceRoot(dir), write: sh.CanWrite})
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

// fileTypes : catégories proposées dans les filtres, par extension.
var fileTypes = map[string][]string{
	"document": {"pdf", "doc", "docx", "odt", "rtf", "txt", "md", "epub"},
	"sheet":    {"xls", "xlsx", "ods", "csv"},
	"slides":   {"ppt", "pptx", "odp"},
	"image":    {"jpg", "jpeg", "png", "gif", "webp", "avif", "bmp", "svg", "heic", "heif", "tif", "tiff"},
	"video":    {"mp4", "mov", "m4v", "webm", "avi", "mkv", "mts", "3gp"},
	"audio":    {"mp3", "ogg", "wav", "m4a", "flac", "aac"},
	"archive":  {"zip", "tar", "gz", "7z", "rar", "bz2", "xz"},
}

// maxResults : au-delà, mieux vaut préciser la recherche.
const maxResults = 100

// searchQuery assemble la requête selon les filtres : champs interrogés (name, folder, content),
// catégorie de fichier, dates de modification. Les paramètres sont toujours liés, jamais collés.
// Sans champs choisis : le nom et le contenu, les mots pouvant aussi se partager entre le nom et son
// dossier (« photos plage »). Le contenu entier d'un dossier qui porte le nom cherché n'est pas listé.
func searchQuery(fields map[string]bool) string {
	inName, mixed, inFolder, inContent := `n LIKE ALL(words)`, `false`, `false`, `false`
	if len(fields) == 0 {
		mixed = `(n LIKE ANY(words) AND d || '/' || n LIKE ALL(words))`
		inContent = `tsv @@ query`
	} else {
		if fields["folder"] {
			// Le dossier qui contient l'élément, ou l'élément lui-même s'il est un dossier.
			inFolder = `(d LIKE ALL(words) OR (is_dir AND n LIKE ALL(words)))`
		}
		if !fields["name"] {
			inName = `false`
		}
		if fields["content"] {
			// Le nom est aussi dans l'index, avec le poids A : on ne garde que le texte du document.
			inContent = `(tsv @@ query AND ts_filter(tsv, '{d}') @@ query)`
		}
	}
	return `WITH q AS (SELECT websearch_to_tsquery('fc_fr', $4) || to_tsquery('fc_fr', $5) AS query,
			unaccent(lower($4)) AS whole, (SELECT array_agg(unaccent(lower(w))) FROM unnest($3::text[]) w) AS words),
		items AS (SELECT path, is_dir, inode, mtime, content, tsv, unaccent(lower(regexp_replace(path, '^.*/', ''))) AS n,
			CASE WHEN position('/' in path) > 0 THEN unaccent(lower(regexp_replace(path, '/[^/]*$', ''))) ELSE '' END AS d
			FROM index_files WHERE space_id = $1 AND ($2 = '' OR path = $2 OR starts_with(path, $2 || '/'))
			AND ($6::text = '' OR ($6 = 'folder' AND is_dir)
				OR (NOT is_dir AND lower(substring(path from '\.([^./]*)$')) = ANY($7::text[])))
			-- Les dossiers n'ont pas de date fiable : un filtre de date ne garde que des fichiers.
			AND (($8::bigint = 0 AND $9::bigint = 0) OR (NOT is_dir AND ($8 = 0 OR mtime >= $8) AND ($9 = 0 OR mtime < $9)))),
		best AS (SELECT path, is_dir, inode, content, tsv, mtime, (CASE
				WHEN ` + inName + ` AND (n = whole OR regexp_replace(n, '\.[^.]*$', '') = whole) THEN 100
				WHEN ` + inName + ` AND starts_with(n, whole) THEN 70
				WHEN ` + inName + ` THEN 50
				WHEN ` + mixed + ` THEN 35
				ELSE 0 END + 30 * ts_rank(tsv, query, 32))::float8 AS score
			FROM items, q WHERE ` + inName + ` OR ` + mixed + ` OR ` + inFolder + ` OR ` + inContent + `
			ORDER BY score DESC, mtime DESC, path LIMIT ` + strconv.Itoa(maxResults) + `)
	SELECT path, is_dir, inode, score, CASE WHEN ` + strconv.FormatBool(inContent != "false") + ` AND content <> '' AND tsv @@ query
		THEN ts_headline('fc_fr', left(content, 100000), query,
			E'StartSel=\x01, StopSel=\x02, MaxFragments=1, MaxWords=26, MinWords=12, FragmentDelimiter=" … "') ELSE '' END
	FROM best, q ORDER BY score DESC, mtime DESC, path`
}

// nearQuery cherche les noms qui ressemblent à la recherche, malgré une faute de frappe.
const nearQuery = `SELECT path, is_dir, inode, score::float8, '' FROM (
		SELECT path, is_dir, inode, word_similarity(unaccent(lower($3)), unaccent(lower(regexp_replace(path, '^.*/', '')))) AS score
		FROM index_files WHERE space_id = $1 AND ($2 = '' OR path = $2 OR starts_with(path, $2 || '/'))) x
	WHERE score >= 0.45 ORDER BY score DESC, path LIMIT 10`

// day lit une date AAAA-MM-JJ (heure du serveur) ; zéro si absente ou invalide.
func day(v string, plus int) int64 {
	d, err := time.ParseInLocation("2006-01-02", v, time.Local)
	if err != nil {
		return 0
	}
	return d.AddDate(0, 0, plus).UnixNano()
}

func (s *Server) search(w http.ResponseWriter, r *http.Request, u user) error {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	out := []result{}
	if len(q) < 2 || len(q) > 200 || strings.ContainsRune(q, 0) {
		return writeJSON(w, http.StatusOK, out)
	}
	fields := map[string]bool{}
	for _, f := range strings.Split(r.URL.Query().Get("fields"), ",") {
		if f == "name" || f == "folder" || f == "content" {
			fields[f] = true
		}
	}
	kind := r.URL.Query().Get("type")
	exts := fileTypes[kind]
	if _, known := fileTypes[kind]; !known && kind != "folder" {
		kind = ""
	}
	after, before := day(r.URL.Query().Get("after"), 0), day(r.URL.Query().Get("before"), 1)
	words := []string{}
	for _, word := range strings.Fields(strings.ReplaceAll(q, `"`, " ")) {
		words = append(words, "%"+strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(word)+"%")
	}
	if len(words) == 0 {
		return writeJSON(w, http.StatusOK, out)
	}
	scopes, err := s.scopes(r.Context(), u.ID)
	if err != nil {
		return err
	}
	// « in » restreint la recherche à un dossier (et ses sous-dossiers) d'un espace ou d'un partage reçu.
	in := r.URL.Query().Get("in")
	inPath, err := storage.Clean(r.URL.Query().Get("inpath"))
	if err != nil {
		return err
	}
	var kept []scope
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
		sc.from = from
		kept = append(kept, sc)
	}
	if r.URL.Query().Get("mode") == "meaning" {
		found, err := s.searchMeaning(r.Context(), q, kept, kind, exts, after, before)
		if err != nil {
			return err
		}
		return writeJSON(w, http.StatusOK, found)
	}
	for _, sc := range kept {
		found, err := s.collect(r.Context(), sc, searchQuery(fields), sc.space, sc.from, words, q, prefixQuery(q), kind, exts, after, before)
		if err != nil {
			return err
		}
		out = append(out, found...)
	}
	// Rien : des noms proches, si aucun filtre n'explique l'absence de résultat.
	if len(out) == 0 && (len(fields) == 0 || fields["name"]) && kind == "" && after == 0 && before == 0 {
		for _, sc := range kept {
			found, err := s.collect(r.Context(), sc, nearQuery, sc.space, sc.from, q)
			if err != nil {
				return err
			}
			for i := range found {
				found[i].Near = true
			}
			out = append(out, found...)
		}
	}
	// Le meilleur d'abord, qu'il vienne de ses fichiers ou d'un partage. Un élément reçu par deux partages ne
	// compte qu'une fois.
	sort.SliceStable(out, func(i, j int) bool { return out[i].score > out[j].score })
	seen := map[string]bool{}
	out = slices.DeleteFunc(out, func(r result) bool {
		known := seen[r.full]
		seen[r.full] = true
		return known
	})
	return writeJSON(w, http.StatusOK, out[:min(len(out), maxResults)])
}

// collect exécute une recherche dans une portion d'espace et revérifie chaque résultat sur le disque.
func (s *Server) collect(ctx context.Context, sc scope, query string, args ...any) ([]result, error) {
	rows, err := s.DB.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []result
	for rows.Next() {
		var p, snippet string
		var dir bool
		var inode int64
		var score float64
		if err := rows.Scan(&p, &dir, &inode, &score, &snippet); err != nil {
			return nil, err
		}
		if res, ok := sc.result(p, inode); ok {
			res.score = score
			// Sans mot trouvé dans le texte (c'est le nom qui répond), l'extrait n'apprend rien.
			if strings.Contains(snippet, "\x01") {
				res.Snippet = snippet
			}
			out = append(out, res)
		}
	}
	return out, rows.Err()
}

// result décrit un élément trouvé ; faux s'il a disparu ou été remplacé, car l'index peut avoir du retard.
func (sc scope) result(p string, inode int64) (result, bool) {
	full, err := storage.Resolve(sc.root, p)
	if err != nil {
		return result{}, false
	}
	info, err := os.Lstat(full)
	if err != nil || storage.Inode(info) != inode {
		return result{}, false
	}
	rel, _ := sc.within(sc.space, p)
	return result{Space: sc.id, Where: sc.name, Path: rel, Name: path.Base(p), Dir: info.IsDir(),
		Size: info.Size(), Modified: info.ModTime(), full: full}, true
}

// searchPage donne la page d'un PDF qui répond le mieux à une recherche (0 : inconnue).
func (s *Server) searchPage(w http.ResponseWriter, r *http.Request, u user) error {
	l, err := s.resolve(r, u, r.URL.Query().Get("path"), false)
	if err != nil {
		return err
	}
	q := r.URL.Query().Get("q")
	if len(q) > 200 || strings.ContainsRune(q, 0) {
		return errBadInput
	}
	// Les mots peuvent être sur des pages différentes : la page qui les a tous d'abord, sinon la meilleure.
	any := strings.ReplaceAll(prefixQuery(q), "&", "|")
	page := 0
	err = s.DB.QueryRow(r.Context(), `WITH q AS (SELECT websearch_to_tsquery('fc_fr', $3) || to_tsquery('fc_fr', $4) AS whole,
			websearch_to_tsquery('fc_fr', $3) || to_tsquery('fc_fr', $5) AS loose),
		pages AS (SELECT n, to_tsvector('fc_fr', text) AS v FROM index_files,
			regexp_split_to_table(content, E'\f') WITH ORDINALITY AS p(text, n)
			WHERE space_id = $1 AND path = $2 AND position(E'\f' in content) > 0)
		SELECT n FROM pages, q WHERE v @@ loose ORDER BY v @@ whole DESC, ts_rank(v, loose) DESC, n LIMIT 1`,
		l.Space, l.Path, q, prefixQuery(q), any).Scan(&page)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	return writeJSON(w, http.StatusOK, map[string]int{"page": page})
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
	_, contentOn, err := s.choices(r.Context())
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
