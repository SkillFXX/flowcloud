// Package api expose l'API HTTP et sert l'interface.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"flowcloud/internal/office"
	"flowcloud/internal/storage"
)

type Server struct {
	DB    *pgxpool.Pool
	Store *storage.Store
	Web   fs.FS
	// Locales : web/src/locales ; absent, les noms venant des traductions restent en français.
	Locales fs.FS
	Secure  bool // cookie toujours réservé au HTTPS
	Office  office.Config
	// ContentState : état du service d'analyse des documents (voir modules.go) ; absent = disponible.
	ContentState func(context.Context) string

	// TurnstileURL : adresse de vérification de Cloudflare (remplacée dans les tests).
	TurnstileURL string

	modules moduleCache
	dav     davCreds
	// Changed est appelé après toute requête qui a pu modifier le disque.
	Changed func()
	// Revision est le commit installé ; GitHub remplace l'adresse de son API dans les tests.
	Revision string
	// Services : ceux installés avec FlowCloud (COMPOSE_PROFILES), pour l'administration.
	Services []string
	Released string // date de ce commit
	GitHub   string

	updates updateCache
	logins  limiter
	uploads sync.Map // identifiant d'upload -> *sync.Mutex
	thumbs  sync.Map // vignette en fabrication -> *sync.Mutex
	// duplicates : recherche de doublons de chaque personne (identifiant -> *dupJob).
	duplicates sync.Map
	live       liveRooms   // dessins ouverts à plusieurs
	mailDown   atomic.Bool // le dernier envoi d'e-mails a échoué
	// tree garde cohérents le disque et les chemins des partages pendant un déplacement.
	tree      sync.Mutex
	secretKey sync.Once
	secret    []byte // signe les accès aux liens protégés ; renouvelé à chaque démarrage
}

type user struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
	Admin    bool   `json:"admin"`
}

type handler func(w http.ResponseWriter, r *http.Request, u user) error

type httpError struct {
	code int
	msg  string
}

func (e httpError) Error() string { return e.msg }

func fail(code int, msg string) error { return httpError{code, msg} }

var (
	errForbidden = fail(http.StatusForbidden, "accès refusé")
	errBadInput  = fail(http.StatusBadRequest, "requête invalide")
)

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	public := func(pattern string, h func(http.ResponseWriter, *http.Request) error) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) { reply(w, h(w, r)) })
	}
	auth := func(pattern string, h handler) {
		public(pattern, func(w http.ResponseWriter, r *http.Request) error {
			u, err := s.currentUser(r)
			if err != nil {
				return err
			}
			return h(w, r, u)
		})
	}
	admin := func(pattern string, h handler) {
		auth(pattern, func(w http.ResponseWriter, r *http.Request, u user) error {
			if !u.Admin {
				return errForbidden
			}
			return h(w, r, u)
		})
	}

	public("GET /api/status", s.status)
	public("POST /api/setup", s.setup)
	public("POST /api/login", s.login)
	public("POST /api/logout", s.logout)

	auth("GET /api/spaces", s.listSpaces)
	admin("GET /api/groups", s.listGroups)
	admin("POST /api/groups", s.createGroup)
	admin("PUT /api/groups/{id}", s.renameGroup)
	admin("DELETE /api/groups/{id}", s.deleteGroup)
	admin("PUT /api/groups/{id}/members", s.setGroupMember)
	auth("GET /api/groupnames", s.groupNames)
	admin("PUT /api/users/{id}", s.updateUser)
	auth("PUT /api/account/password", s.changePassword)
	auth("GET /api/spaces/{space}/details", s.details)
	auth("GET /api/pins", s.listPins)
	auth("POST /api/pins", s.createPin)
	auth("DELETE /api/pins/{id}", s.deletePin)
	auth("GET /api/spaces/{space}/zip", s.zipSelection)
	admin("GET /api/users", s.listUsers)
	admin("POST /api/users", s.createUser)

	auth("GET /api/spaces/{space}/files", s.listFiles)
	auth("GET /api/spaces/{space}/content", s.content)
	auth("GET /api/spaces/{space}/thumb", s.fileThumb)
	auth("GET /api/storage", s.diskUsage)
	auth("GET /api/storage/details", s.storageDetails)
	auth("GET /api/storage/duplicates", s.getDuplicates)
	auth("POST /api/storage/duplicates", s.startDuplicates)
	auth("GET /api/spaces/{space}/page", s.searchPage)
	auth("GET /api/spaces/{space}/draw", s.liveDraw)
	auth("PUT /api/spaces/{space}/mark", s.setMark)
	auth("GET /api/recent", s.recent)
	auth("GET /api/favorites", s.favorites)
	auth("POST /api/spaces/{space}/folders", s.makeFolder)
	auth("POST /api/spaces/{space}/move", s.move)
	auth("POST /api/spaces/{space}/summary", s.summarize)
	admin("GET /api/ai/models", s.aiModels)
	auth("POST /api/spaces/{space}/extract", s.extract)
	auth("PUT /api/spaces/{space}/text", s.saveText)
	auth("POST /api/spaces/{space}/copy", s.copyItem)
	auth("DELETE /api/spaces/{space}/files", s.remove)
	auth("GET /api/spaces/{space}/versions", s.listVersions)
	auth("GET /api/spaces/{space}/versions/{id}", s.versionContent)
	auth("POST /api/spaces/{space}/versions/{id}/restore", s.restoreVersion)
	auth("DELETE /api/spaces/{space}/versions/{id}", s.deleteVersion)
	auth("GET /api/spaces/{space}/trash", s.listTrash)
	auth("POST /api/spaces/{space}/trash/{id}/restore", s.restore)
	auth("DELETE /api/spaces/{space}/trash/{id}", s.purge)
	auth("DELETE /api/spaces/{space}/trash", s.emptyTrash)

	auth("POST /api/spaces/{space}/uploads", s.createUpload)
	auth("HEAD /api/uploads/{id}", s.uploadOffset)
	auth("PATCH /api/uploads/{id}", s.uploadChunk)

	auth("GET /api/people", s.people)
	auth("GET /api/account", s.getProfile)
	auth("PUT /api/account", s.setProfile)
	auth("PUT /api/account/preferences", s.setPreferences)
	auth("GET /api/account/mail", s.getMailChoices)
	auth("PUT /api/account/mail", s.setMailChoices)
	auth("PUT /api/account/avatar", s.setAvatar)
	auth("DELETE /api/account/avatar", s.removeAvatar)
	auth("GET /api/avatar/{username}", s.avatar)
	admin("PUT /api/users/{id}/profile", s.manageUser)
	auth("GET /api/spaces/{space}/shares", s.itemShares)
	auth("POST /api/spaces/{space}/shares", s.createShare)
	auth("GET /api/shares", s.myShares)
	auth("GET /api/shared-with-me", s.sharedWithMe)
	auth("PUT /api/shares/{id}", s.updateShare)
	auth("DELETE /api/shares/{id}", s.deleteShare)
	auth("POST /api/shares/{id}/reactivate", s.reactivateShare)

	public("GET /api/public/{token}", s.publicInfo)
	public("POST /api/public/{token}/unlock", s.publicUnlock)
	public("GET /api/public/{token}/files", s.publicFiles)
	public("GET /api/public/{token}/content", s.publicContent)

	auth("GET /api/spaces/{space}/editor", s.editor)
	auth("POST /api/spaces/{space}/documents", s.createDocument)
	public("GET /api/onlyoffice/file", s.officeFile)
	public("POST /api/onlyoffice/callback", s.officeCallback)

	auth("GET /api/search", s.search)
	auth("GET /api/search/status", s.searchStatus)
	admin("POST /api/rescan", s.rescan)
	admin("GET /api/settings", s.getSettings)
	admin("PUT /api/settings", s.setSettings)
	admin("POST /api/reindex", s.reindex)
	admin("POST /api/mail/test", s.testMail)
	admin("GET /api/update", s.checkUpdate)

	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		reply(w, fail(http.StatusNotFound, "introuvable"))
	})
	mux.Handle("/", s.spa())
	secured := protect(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet || r.Method == http.MethodHead {
			mux.ServeHTTP(w, r)
			return
		}
		// Seule une requête acceptée a pu modifier le disque : un inconnu ne doit pas pouvoir
		// provoquer des rescans en boucle.
		out := &statusWriter{ResponseWriter: w, code: http.StatusOK}
		mux.ServeHTTP(out, r)
		// Ouvrir un fichier ou le mettre en favori ne change rien sur le disque.
		if out.code < 400 && !strings.HasSuffix(r.URL.Path, "/mark") {
			s.changed()
		}
	}))
	// WebDAV a sa propre authentification (Basic) et n'envoie pas l'en-tête des pages du site.
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == davPrefix || strings.HasPrefix(r.URL.Path, davPrefix+"/") {
			s.davServe(w, r)
			return
		}
		secured.ServeHTTP(w, r)
	})
}

type statusWriter struct {
	http.ResponseWriter
	code int
}

func (w *statusWriter) WriteHeader(code int) {
	w.code = code
	w.ResponseWriter.WriteHeader(code)
}

// protect bloque les requêtes venues d'un autre site : toute modification doit porter un
// en-tête qu'un formulaire ou une page tierce ne peut pas ajouter.
func protect(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("Content-Security-Policy", "frame-ancestors 'self'; base-uri 'self'")
		if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Header.Get("X-FlowCloud") == "" &&
			r.URL.Path != "/api/onlyoffice/callback" {
			reply(w, errForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// Derrière un reverse proxy (adresse locale ou privée), l'adresse du visiteur est la dernière
// ajoutée à X-Forwarded-For.
func clientIP(r *http.Request) string {
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	if a := net.ParseIP(ip); a != nil && (a.IsLoopback() || a.IsPrivate()) {
		if f := r.Header.Get("X-Forwarded-For"); f != "" {
			parts := strings.Split(f, ",")
			return strings.TrimSpace(parts[len(parts)-1])
		}
	}
	return ip
}

func (s *Server) secure(r *http.Request) bool {
	return s.Secure || r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https"
}

func (s *Server) changed() {
	if s.Changed != nil {
		s.Changed()
	}
}

// spa sert les fichiers de l'interface, et index.html pour les routes côté client.
func (s *Server) spa() http.Handler {
	files := http.FileServerFS(s.Web)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := fs.Stat(s.Web, strings.TrimPrefix(r.URL.Path, "/")); err != nil {
			r.URL.Path = "/"
		}
		files.ServeHTTP(w, r)
	})
}

func reply(w http.ResponseWriter, err error) {
	if err == nil {
		return
	}
	code, msg := http.StatusInternalServerError, "erreur interne"
	var he httpError
	var pg *pgconn.PgError
	switch {
	case errors.As(err, &he):
		code, msg = he.code, he.msg
	case errors.Is(err, syscall.ENOTDIR), errors.Is(err, syscall.ENAMETOOLONG):
		code, msg = http.StatusBadRequest, storage.ErrBadPath.Error()
	case errors.Is(err, storage.ErrBadPath):
		code, msg = http.StatusBadRequest, err.Error()
	case errors.Is(err, storage.ErrExists):
		code, msg = http.StatusConflict, err.Error()
	case errors.Is(err, storage.ErrNotFound), errors.Is(err, pgx.ErrNoRows):
		code, msg = http.StatusNotFound, storage.ErrNotFound.Error()
	case errors.As(err, &pg) && pg.Code == "23505":
		code, msg = http.StatusConflict, storage.ErrExists.Error()
	default:
		log.Print(err)
	}
	writeJSON(w, code, map[string]string{"error": msg})
}

func writeJSON(w http.ResponseWriter, code int, v any) error {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	return json.NewEncoder(w).Encode(v)
}

func readJSON(w http.ResponseWriter, r *http.Request, v any) error {
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(v) != nil {
		return errBadInput
	}
	return nil
}

func pathID(r *http.Request, name string) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil {
		return 0, errBadInput
	}
	return id, nil
}

func (s *Server) tx(ctx context.Context, f func(pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, s.DB, f)
}
