package api

import (
	"net/http"
	"runtime"

	"flowcloud/internal/index"
)

func (s *Server) getSettings(w http.ResponseWriter, r *http.Request, _ user) error {
	var out struct {
		index.Settings
		Cores int `json:"cores"`
		Queue struct {
			Photos    int `json:"photos"`
			Videos    int `json:"videos"`
			Documents int `json:"documents"`
			Failed    int `json:"failed"`
		} `json:"queue"`
	}
	var err error
	if out.Settings, err = (&index.Indexer{DB: s.DB}).LoadSettings(r.Context()); err != nil {
		return err
	}
	out.Cores = runtime.NumCPU()
	q := &out.Queue
	if err := s.DB.QueryRow(r.Context(), `SELECT
		(SELECT count(*) FROM media WHERE status = 'pending'),
		(SELECT count(*) FROM media WHERE status = 'transcode'),
		(SELECT count(*) FROM index_files WHERE status = 'pending'),
		(SELECT count(*) FROM media WHERE status = 'error') + (SELECT count(*) FROM index_files WHERE status = 'error')`).
		Scan(&q.Photos, &q.Videos, &q.Documents, &q.Failed); err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, out)
}

func (s *Server) setSettings(w http.ResponseWriter, r *http.Request, _ user) error {
	var in index.Settings
	if err := readJSON(w, r, &in); err != nil {
		return err
	}
	if in.Workers < 1 || in.Workers > 16 || in.Threads < 1 || in.Threads > 256 {
		return errBadInput
	}
	if _, err := s.DB.Exec(r.Context(), `UPDATE settings SET workers = $1, threads = $2, transcode = $3, content = $4`,
		in.Workers, in.Threads, in.Transcode, in.Content); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
