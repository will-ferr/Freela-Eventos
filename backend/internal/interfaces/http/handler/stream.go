package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	appnotify "github.com/will-ferr/Freela-Eventos/backend/internal/application/notify"
	"github.com/will-ferr/Freela-Eventos/backend/internal/domain/notify"
	"github.com/will-ferr/Freela-Eventos/backend/internal/domain/shared"
	"github.com/will-ferr/Freela-Eventos/backend/internal/infrastructure/realtime"
	"github.com/will-ferr/Freela-Eventos/backend/internal/interfaces/http/middleware"
	"github.com/will-ferr/Freela-Eventos/backend/internal/interfaces/http/response"
)

type StreamTickets interface {
	IssueStreamTicket(a shared.Actor, now time.Time) (string, error)
	ParseStreamTicket(raw string) (shared.Actor, error)
}

type Subscriber interface {
	Subscribe(user uuid.UUID) (<-chan realtime.Event, func(), bool)
}

// StreamHandler entrega notificações em tempo real via Server-Sent Events.
//
// O EventSource do navegador não envia o header Authorization, então o cliente
// troca o access token por um ticket de 1 minuto (audience própria) e o passa na
// URL. O ticket só abre o stream; não serve para chamar a API.
type StreamHandler struct {
	tickets   StreamTickets
	hub       Subscriber
	notify    *appnotify.Service
	heartbeat time.Duration
}

func NewStreamHandler(t StreamTickets, hub Subscriber, n *appnotify.Service) *StreamHandler {
	return &StreamHandler{tickets: t, hub: hub, notify: n, heartbeat: 25 * time.Second}
}

// StreamTicket godoc
//
//	@Summary	Ticket de 1 minuto para abrir o stream de notificações
//	@Tags		notificações
//	@Security	BearerAuth
//	@Success	200	{object}	map[string]string
//	@Router		/notifications/stream-ticket [post]
func (h *StreamHandler) StreamTicket(c *gin.Context) {
	t, err := h.tickets.IssueStreamTicket(middleware.Actor(c), time.Now())
	if err != nil {
		fail(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{"ticket": t})
}

// Stream godoc
//
//	@Summary		Stream de notificações (text/event-stream)
//	@Description	Eventos: "ready" (com unread), "notification" (NotificationDTO + unread). Comentários a cada 25 s mantêm a conexão viva.
//	@Tags			notificações
//	@Param			ticket	query	string	true	"ticket de /notifications/stream-ticket"
//	@Produce		text/event-stream
//	@Success		200
//	@Router			/notifications/stream [get]
func (h *StreamHandler) Stream(c *gin.Context) {
	actor, err := h.tickets.ParseStreamTicket(c.Query("ticket"))
	if err != nil {
		response.AbortWith(c, http.StatusUnauthorized, "TOKEN_EXPIRED", "Ticket inválido ou expirado.")
		return
	}
	events, cancel, ok := h.hub.Subscribe(actor.UserID)
	if !ok {
		response.AbortWith(c, http.StatusTooManyRequests, "TOO_MANY_STREAMS", "Muitas conexões abertas.")
		return
	}
	defer cancel()

	// O servidor tem WriteTimeout; um stream longo precisa desligá-lo.
	rc := http.NewResponseController(c.Writer)
	_ = rc.SetWriteDeadline(time.Time{})

	w := c.Writer
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no") // Nginx: não bufferizar
	w.WriteHeader(http.StatusOK)

	ctx := c.Request.Context()
	unread, _ := h.notify.UnreadCount(ctx, actor)
	if writeEvent(w, "ready", gin.H{"unread": unread}) != nil || rc.Flush() != nil {
		return
	}
	tick := time.NewTicker(h.heartbeat)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil || rc.Flush() != nil {
				return
			}
		case e, open := <-events:
			if !open {
				return // servidor encerrando
			}
			payload := e.Data
			if n, ok := e.Data.(notify.Notification); ok {
				count, _ := h.notify.UnreadCount(ctx, actor)
				payload = gin.H{"notification": notificationDTO(n), "unread": count}
			}
			if writeEvent(w, e.Name, payload) != nil || rc.Flush() != nil {
				return
			}
		}
	}
}

func writeEvent(w http.ResponseWriter, name string, data any) error {
	b, err := json.Marshal(data)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", name, b)
	return err
}
