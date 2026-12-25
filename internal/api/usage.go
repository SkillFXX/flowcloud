// Vue de l'espace occupé : par type, plus gros fichiers et doublons. Lue dans l'index, donc sans
// parcourir le disque ; seuls les doublons possibles sont ouverts.
package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"sort"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"flowcloud/internal/storage"
)

const (
	minDuplicate = 64 << 10  // en dessous, un doublon ne vaut pas la peine d'être signalé
	sampleSize   = 64 << 10  // début et fin comparés avant de lire un fichier en entier
	maxGroups    = 100       // groupes de doublons montrés
	hashTimeout  = time.Hour // une recherche interrompue reprend où elle en était
)

type typeUsage struct {
	Type  string `json:"type"`
	Size  int64  `json:"size"`
	Count int64  `json:"count"`
}

func (s *Server) storageDetails(w http.ResponseWriter, r *http.Request, u user) error {
	ctx := r.Context()
	out := struct {
		Types    []typeUsage `json:"types"`
		Trash    int64       `json:"trash"`
		Versions int64       `json:"versions"`
		Biggest  []fileItem  `json:"biggest"`
	}{Types: []typeUsage{}, Biggest: []fileItem{}}
	rows, err := s.DB.Query(ctx, `SELECT coalesce(lower(substring(path from '\.([^./]*)$')), ''), sum(size)::bigint, count(*)
		FROM index_files i JOIN spaces sp ON sp.id = i.space_id WHERE sp.owner_id = $1 AND NOT is_dir GROUP BY 1`, u.ID)
	if err != nil {
		return err
	}
	kinds := map[string]string{}
	for kind, exts := range fileTypes {
		for _, e := range exts {
			kinds[e] = kind
		}
	}
	sums := map[string]*typeUsage{}
	var ext string
	var size, count int64
	if _, err := pgx.ForEachRow(rows, []any{&ext, &size, &count}, func() error {
		kind := kinds[ext]
		if kind == "" {
			kind = "other"
		}
		if sums[kind] == nil {
			sums[kind] = &typeUsage{Type: kind}
		}
		sums[kind].Size += size
		sums[kind].Count += count
		return nil
	}); err != nil {
		return err
	}
	for _, v := range sums {
		out.Types = append(out.Types, *v)
	}
	sort.Slice(out.Types, func(i, j int) bool { return out.Types[i].Size > out.Types[j].Size })
	if err := s.DB.QueryRow(ctx, `SELECT
		(SELECT coalesce(sum(t.size), 0)::bigint FROM trash t JOIN spaces sp ON sp.id = t.space_id WHERE sp.owner_id = $1),
		(SELECT coalesce(sum(v.size), 0)::bigint FROM versions v JOIN spaces sp ON sp.id = v.space_id WHERE sp.owner_id = $1)`,
		u.ID).Scan(&out.Trash, &out.Versions); err != nil {
		return err
	}
	scopes, err := s.scopes(ctx, u.ID)
	if err != nil {
		return err
	}
	rows, err = s.DB.Query(ctx, `SELECT i.space_id, i.path FROM index_files i JOIN spaces sp ON sp.id = i.space_id
		WHERE sp.owner_id = $1 AND NOT is_dir AND size > 0 ORDER BY size DESC LIMIT 50`, u.ID)
	if err != nil {
		return err
	}
	var space int64
	var p string
	if _, err := pgx.ForEachRow(rows, []any{&space, &p}, func() error {
		if it, ok := item(scopes, space, p); ok {
			out.Biggest = append(out.Biggest, it)
		}
		return nil
	}); err != nil {
		return err
	}
	if err := s.starItems(ctx, u, pointers(out.Biggest)); err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, out)
}

// dupJob est la recherche de doublons d'une personne, menée en arrière-plan.
type dupJob struct {
	mu          sync.Mutex
	running     bool
	failed      bool
	done, total int
	groups      [][]dupFile
}

type dupFile struct {
	Space int64
	Path  string
	Size  int64
	Inode int64
	Hash  string
	Dir   string
}

// dupSlot : une recherche à la fois, elle lit beaucoup le disque.
var dupSlot = make(chan struct{}, 1)

// startDuplicates lance la recherche, si elle ne tourne pas déjà.
func (s *Server) startDuplicates(w http.ResponseWriter, r *http.Request, u user) error {
	v, _ := s.duplicates.LoadOrStore(u.ID, &dupJob{})
	job := v.(*dupJob)
	job.mu.Lock()
	defer job.mu.Unlock()
	if !job.running {
		job.running, job.failed, job.done, job.total = true, false, 0, 0
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), hashTimeout)
			defer cancel()
			dupSlot <- struct{}{}
			defer func() { <-dupSlot }()
			groups, err := s.findDuplicates(ctx, u.ID, job)
			if err != nil {
				log.Print("doublons : ", err)
			}
			job.mu.Lock()
			job.running, job.failed, job.groups = false, err != nil, groups
			job.mu.Unlock()
		}()
	}
	w.WriteHeader(http.StatusAccepted)
	return nil
}

func (s *Server) getDuplicates(w http.ResponseWriter, r *http.Request, u user) error {
	out := struct {
		Searched bool         `json:"searched"`
		Running  bool         `json:"running"`
		Failed   bool         `json:"failed"`
		Done     int          `json:"done"`
		Total    int          `json:"total"`
		Groups   [][]fileItem `json:"groups"`
	}{Groups: [][]fileItem{}}
	v, ok := s.duplicates.Load(u.ID)
	if !ok {
		return writeJSON(w, http.StatusOK, out)
	}
	job := v.(*dupJob)
	job.mu.Lock()
	out.Searched, out.Running, out.Failed, out.Done, out.Total = !job.running, job.running, job.failed, job.done, job.total
	groups := job.groups
	job.mu.Unlock()
	scopes, err := s.scopes(r.Context(), u.ID)
	if err != nil {
		return err
	}
	for _, g := range groups {
		var items []fileItem
		for _, f := range g {
			// Un fichier supprimé ou modifié depuis n'est plus un doublon.
			if it, ok := item(scopes, f.Space, f.Path); ok && it.Size == f.Size {
				items = append(items, it)
			}
		}
		if err := s.starItems(r.Context(), u, pointers(items)); err != nil {
			return err
		}
		if len(items) > 1 {
			out.Groups = append(out.Groups, items)
		}
		if len(out.Groups) == maxGroups {
			break
		}
	}
	return writeJSON(w, http.StatusOK, out)
}

// findDuplicates compare les fichiers de même taille : début et fin d'abord, puis tout le contenu. Les
// empreintes complètes restent dans l'index tant que le fichier ne change pas.
func (s *Server) findDuplicates(ctx context.Context, owner int64, job *dupJob) ([][]dupFile, error) {
	rows, err := s.DB.Query(ctx, `SELECT space_id, path, size, inode, hash, dir FROM (
			SELECT i.*, sp.dir, count(*) OVER (PARTITION BY i.size) AS same FROM index_files i
			JOIN spaces sp ON sp.id = i.space_id WHERE sp.owner_id = $1 AND NOT i.is_dir AND i.size >= $2) x
		WHERE same > 1 ORDER BY size DESC, path`, owner, minDuplicate)
	if err != nil {
		return nil, err
	}
	files, err := pgx.CollectRows(rows, pgx.RowToStructByPos[dupFile])
	if err != nil {
		return nil, err
	}
	job.mu.Lock()
	job.total = len(files)
	job.mu.Unlock()
	step := func(n int) {
		job.mu.Lock()
		job.done += n
		job.mu.Unlock()
	}
	var out [][]dupFile
	for start := 0; start < len(files); {
		end := start
		for end < len(files) && files[end].Size == files[start].Size {
			end++
		}
		samples := map[string][]dupFile{}
		inodes := map[int64]bool{}
		for _, f := range files[start:end] {
			// Un lien dur n'occupe pas de place en plus.
			full, err := storage.Resolve(s.Store.SpaceRoot(f.Dir), f.Path)
			if err != nil || inodes[f.Inode] {
				continue
			}
			inodes[f.Inode] = true
			if key, err := digest(ctx, full, f.Size, true); err == nil {
				samples[key] = append(samples[key], f)
			}
		}
		same := map[string][]dupFile{}
		for _, list := range samples {
			if len(list) < 2 {
				continue
			}
			for _, f := range list {
				if f.Hash == "" {
					full, err := storage.Resolve(s.Store.SpaceRoot(f.Dir), f.Path)
					if err != nil {
						continue
					}
					f.Hash, err = digest(ctx, full, f.Size, false)
					if ctx.Err() != nil {
						return out, ctx.Err()
					}
					if err != nil {
						continue
					}
					if _, err := s.DB.Exec(ctx, `UPDATE index_files SET hash = $5
						WHERE space_id = $1 AND path = $2 AND inode = $3 AND size = $4`, f.Space, f.Path, f.Inode, f.Size, f.Hash); err != nil {
						return out, err
					}
				}
				same[f.Hash] = append(same[f.Hash], f)
			}
		}
		for _, list := range same {
			if len(list) > 1 {
				out = append(out, list)
			}
		}
		step(end - start)
		start = end
	}
	// Ce qui libérerait le plus de place en premier.
	sort.SliceStable(out, func(i, j int) bool {
		return out[i][0].Size*int64(len(out[i])-1) > out[j][0].Size*int64(len(out[j])-1)
	})
	return out, nil
}

var errResized = errors.New("fichier modifié pendant la lecture")

// digest calcule l'empreinte d'un fichier, ou de son début et de sa fin seulement.
func digest(ctx context.Context, full string, size int64, sample bool) (string, error) {
	f, err := os.Open(full)
	if err != nil {
		return "", err
	}
	defer f.Close()
	if info, err := f.Stat(); err != nil || info.Size() != size {
		return "", errResized
	}
	h := sha256.New()
	if sample {
		if _, err := io.Copy(h, io.NewSectionReader(f, 0, sampleSize)); err != nil {
			return "", err
		}
		if _, err := io.Copy(h, io.NewSectionReader(f, max(0, size-sampleSize), sampleSize)); err != nil {
			return "", err
		}
	} else {
		buf := make([]byte, 1<<20)
		for {
			n, err := f.Read(buf)
			h.Write(buf[:n])
			if err == io.EOF {
				break
			}
			if err != nil {
				return "", err
			}
			if ctx.Err() != nil {
				return "", ctx.Err()
			}
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
