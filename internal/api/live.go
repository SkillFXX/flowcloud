// Dessins à plusieurs : un relais entre ceux qui ont ouvert le même fichier. Il ne garde ni ne lit le
// dessin. Un seul participant, le « pilote », enregistre le fichier par le chemin habituel.
package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"sync"
	"time"

	"github.com/coder/websocket"

	"flowcloud/internal/storage"
)

const (
	liveCheck = 30 * time.Second // droits relus et connexion vérifiée
	livePeers = 30               // par dessin
)

type liveKey struct {
	space int64
	path  string
}

type livePeer struct {
	id    int64
	name  string
	write bool
	away  bool // onglet caché : le navigateur y ralentit les minuteurs
	out   chan []byte
	quit  context.CancelFunc
}

type liveRooms struct {
	mu    sync.Mutex
	next  int64
	rooms map[liveKey]*liveRoom
}

type liveRoom struct {
	peers  []*livePeer // par ordre d'arrivée
	leader *livePeer
}

type liveMessage struct {
	Type   string          `json:"type"`
	ID     int64           `json:"id,omitempty"`   // welcome : soi ; join : l'arrivant
	From   int64           `json:"from,omitempty"` // auteur d'un message relayé
	Leader bool            `json:"leader,omitempty"`
	Peers  []liveName      `json:"peers,omitempty"`
	Data   json.RawMessage `json:"data,omitempty"`
}

type liveName struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// send ne bloque jamais : un participant trop lent est déconnecté, il se resynchronisera en revenant.
func (p *livePeer) send(m liveMessage) {
	raw, err := json.Marshal(m)
	if err != nil {
		return
	}
	select {
	case p.out <- raw:
	default:
		p.quit()
	}
}

// settle désigne le pilote et annonce qui est là. Verrou tenu.
func (r *liveRoom) settle() {
	var first, best *livePeer
	stays := false
	names := []liveName{}
	for _, p := range r.peers {
		names = append(names, liveName{p.id, p.name})
		if !p.write {
			continue
		}
		if first == nil {
			first = p
		}
		if best == nil && !p.away {
			best = p
		}
		stays = stays || (p == r.leader && !p.away)
	}
	if !stays {
		if best == nil {
			best = first
		}
		r.leader = best
	}
	for _, p := range r.peers {
		p.send(liveMessage{Type: "peers", Leader: p == r.leader, Peers: names})
	}
}

func (l *liveRooms) join(key liveKey, p *livePeer) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.rooms == nil {
		l.rooms = map[liveKey]*liveRoom{}
	}
	room := l.rooms[key]
	if room == nil {
		room = &liveRoom{}
		l.rooms[key] = room
	}
	if len(room.peers) >= livePeers {
		return false
	}
	l.next++
	p.id = l.next
	p.send(liveMessage{Type: "welcome", ID: p.id})
	// Le pilote envoie à l'arrivant le dessin en cours, plus récent que le fichier.
	if room.leader != nil {
		room.leader.send(liveMessage{Type: "join", ID: p.id})
	}
	room.peers = append(room.peers, p)
	room.settle()
	return true
}

func (l *liveRooms) leave(key liveKey, p *livePeer) {
	l.mu.Lock()
	defer l.mu.Unlock()
	room := l.rooms[key]
	for i, q := range room.peers {
		if q == p {
			room.peers = append(room.peers[:i], room.peers[i+1:]...)
			break
		}
	}
	if len(room.peers) == 0 {
		delete(l.rooms, key)
		return
	}
	room.settle()
}

// receive relaie un message. Un lecteur n'envoie rien aux autres.
func (l *liveRooms) receive(key liveKey, p *livePeer, raw []byte) {
	var m struct {
		Type string          `json:"type"`
		To   int64           `json:"to"` // un seul destinataire
		Away bool            `json:"away"`
		Data json.RawMessage `json:"data"`
	}
	if json.Unmarshal(raw, &m) != nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	room := l.rooms[key]
	switch m.Type {
	case "away":
		if p.away != m.Away {
			p.away = m.Away
			room.settle()
		}
	case "scene", "pointer":
		if !p.write {
			return
		}
		for _, q := range room.peers {
			if q != p && (m.To == 0 || m.To == q.id) {
				q.send(liveMessage{Type: m.Type, From: p.id, Data: m.Data})
			}
		}
	}
}

func (l *liveRooms) setWrite(key liveKey, p *livePeer, write bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if p.write != write {
		p.write = write
		l.rooms[key].settle()
	}
}

// liveDraw ouvre la liaison d'un participant.
func (s *Server) liveDraw(w http.ResponseWriter, r *http.Request, u user) error {
	if !s.drawOn(r.Context()) {
		return storage.ErrNotFound
	}
	p := r.URL.Query().Get("path")
	l, err := s.resolve(r, u, p, false)
	if err != nil {
		return err
	}
	if info, err := os.Lstat(l.Full); err != nil || !info.Mode().IsRegular() {
		return storage.ErrNotFound
	}
	// Seule une page de ce site peut se connecter. Derrière un proxy, l'hôte vu du navigateur peut différer de
	// celui reçu ici ; une page tierce ne peut ajouter aucun en-tête.
	origins := []string{}
	if h := r.Header.Get("X-Forwarded-Host"); h != "" {
		origins = append(origins, h)
	}
	if _, site, _ := s.mailConfig(r.Context()); site != "" {
		if u, err := url.Parse(site); err == nil && u.Host != "" {
			origins = append(origins, u.Host)
		}
	}
	c, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: origins})
	if err != nil {
		return nil // la réponse est déjà partie
	}
	defer c.CloseNow()
	c.SetReadLimit(maxText + 1<<20)
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	peer := &livePeer{name: s.displayName(ctx, u.Username), write: l.Role != "viewer", out: make(chan []byte, 128), quit: cancel}
	key := liveKey{l.Space, l.Path}
	if !s.live.join(key, peer) {
		c.Close(websocket.StatusTryAgainLater, "trop de participants")
		return nil
	}
	defer s.live.leave(key, peer)

	go func() {
		defer cancel()
		check := time.NewTicker(liveCheck)
		defer check.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case raw := <-peer.out:
				wctx, done := context.WithTimeout(ctx, 20*time.Second)
				err := c.Write(wctx, websocket.MessageText, raw)
				done()
				if err != nil {
					return
				}
			case <-check.C:
				// Session fermée, partage retiré ou fichier déplacé : la liaison s'arrête.
				if _, err := s.currentUser(r); err != nil {
					return
				}
				now, err := s.resolve(r, u, p, false)
				if err != nil || (liveKey{now.Space, now.Path}) != key {
					return
				}
				s.live.setWrite(key, peer, now.Role != "viewer")
				pctx, done := context.WithTimeout(ctx, 20*time.Second)
				err = c.Ping(pctx)
				done()
				if err != nil {
					return
				}
			}
		}
	}()
	for {
		_, raw, err := c.Read(ctx)
		if err != nil {
			return nil
		}
		s.live.receive(key, peer, raw)
	}
}
