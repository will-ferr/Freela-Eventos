// Package realtime distribui eventos para conexões abertas (Server-Sent Events).
package realtime

import (
	"sync"

	"github.com/google/uuid"
)

// Event é o que chega ao navegador: um nome e um payload já serializável.
type Event struct {
	Name string
	Data any
}

// Hub é um pub/sub em memória por usuário. Cada aba aberta é um assinante.
//
// Limitação (ver docs/seguranca.md): com mais de uma réplica da API, cada uma só
// conhece as próprias conexões — o frontend continua com polling de reserva.
type Hub struct {
	mu     sync.Mutex
	subs   map[uuid.UUID]map[chan Event]struct{}
	closed bool
	// MaxPerUser limita conexões simultâneas por usuário (abas/dispositivos).
	MaxPerUser int
}

func NewHub() *Hub { return &Hub{subs: map[uuid.UUID]map[chan Event]struct{}{}, MaxPerUser: 5} }

// Subscribe devolve o canal de eventos e a função que encerra a assinatura.
// ok=false quando o hub está fechado ou o usuário atingiu o limite de conexões.
func (h *Hub) Subscribe(user uuid.UUID) (ch <-chan Event, cancel func(), ok bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed || len(h.subs[user]) >= h.MaxPerUser {
		return nil, func() {}, false
	}
	c := make(chan Event, 16)
	if h.subs[user] == nil {
		h.subs[user] = map[chan Event]struct{}{}
	}
	h.subs[user][c] = struct{}{}
	var once sync.Once
	return c, func() {
		once.Do(func() {
			h.mu.Lock()
			defer h.mu.Unlock()
			if _, exists := h.subs[user][c]; exists {
				delete(h.subs[user], c)
				close(c)
				if len(h.subs[user]) == 0 {
					delete(h.subs, user)
				}
			}
		})
	}, true
}

// Publish entrega sem bloquear: se o cliente está lento (buffer cheio), o evento é
// descartado para ele — o contador de não lidas se corrige no próximo evento/polling.
func (h *Hub) Publish(user uuid.UUID, e Event) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for c := range h.subs[user] {
		select {
		case c <- e:
		default:
		}
	}
}

// Close encerra todas as conexões (graceful shutdown do servidor).
func (h *Hub) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closed = true
	for user, set := range h.subs {
		for c := range set {
			close(c)
		}
		delete(h.subs, user)
	}
}

func (h *Hub) Connections() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	n := 0
	for _, set := range h.subs {
		n += len(set)
	}
	return n
}
