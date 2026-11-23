package handler

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	appdash "github.com/will-ferr/Freela-Eventos/backend/internal/application/dashboard"
	appid "github.com/will-ferr/Freela-Eventos/backend/internal/application/identity"
	appnotify "github.com/will-ferr/Freela-Eventos/backend/internal/application/notify"
	"github.com/will-ferr/Freela-Eventos/backend/internal/domain/identity"
	"github.com/will-ferr/Freela-Eventos/backend/internal/domain/notify"
	"github.com/will-ferr/Freela-Eventos/backend/internal/domain/text"
	"github.com/will-ferr/Freela-Eventos/backend/internal/interfaces/http/middleware"
)

// PlatformHandler reúne painéis, notificações e administração de usuários.
type PlatformHandler struct {
	dash   *appdash.Service
	notify *appnotify.Service
	users  *appid.Service
}

func NewPlatformHandler(d *appdash.Service, n *appnotify.Service, u *appid.Service) *PlatformHandler {
	return &PlatformHandler{dash: d, notify: n, users: u}
}

// Dashboard godoc
//
//	@Summary		Indicadores do painel conforme o perfil
//	@Description	Freelancer, contratante e administrador recebem conjuntos diferentes de indicadores.
//	@Tags			painel
//	@Security		BearerAuth
//	@Success		200	{object}	map[string]any
//	@Router			/dashboard [get]
func (h *PlatformHandler) Dashboard(c *gin.Context) {
	actor := middleware.Actor(c)
	ctx := c.Request.Context()
	switch actor.Role {
	case "freelancer":
		d, err := h.dash.Freelancer(ctx, actor)
		if err != nil {
			fail(c, err)
			return
		}
		s := d.Stats
		c.JSON(http.StatusOK, gin.H{"role": "freelancer", "stats": gin.H{
			"pending_applications": s.PendingApplications, "completed_works": s.CompletedWorks,
			"earned_month_cents": s.EarnedMonthCents, "pending_cents": s.PendingCents,
			"availability_slots": s.AvailabilitySlots, "rating_avg": s.RatingAvg, "rating_count": s.RatingCount,
		}, "upcoming": mapSlice(d.Upcoming, scheduleDTO)})
	case "contractor":
		d, err := h.dash.Contractor(ctx, actor)
		if err != nil {
			fail(c, err)
			return
		}
		s := d.Stats
		c.JSON(http.StatusOK, gin.H{"role": "contractor", "stats": gin.H{
			"active_events": s.ActiveEvents, "open_opportunities": s.OpenOpportunities,
			"pending_applications": s.PendingApplications, "hired_professionals": s.HiredProfessionals,
			"spent_month_cents": s.SpentMonthCents, "pending_cents": s.PendingCents,
		}, "upcoming": mapSlice(d.Upcoming, scheduleDTO)})
	default:
		d, err := h.dash.Admin(ctx)
		if err != nil {
			fail(c, err)
			return
		}
		s := d.Stats
		c.JSON(http.StatusOK, gin.H{"role": "admin", "stats": gin.H{
			"freelancers": s.Freelancers, "contractors": s.Contractors, "events": s.Events,
			"completed_works": s.CompletedWorks, "paid_cents": s.PaidCents, "open_opportunities": s.OpenOpportunities,
		}, "growth": mapSlice(d.Growth, func(p appdash.MonthPoint) gin.H {
			return gin.H{"month": p.Month, "freelancers": p.Freelancers, "contractors": p.Contractors,
				"works": p.Works, "paid_cents": p.PaidCents}
		})})
	}
}

type NotificationDTO struct {
	ID        uuid.UUID  `json:"id"`
	Kind      string     `json:"kind"`
	Title     string     `json:"title"`
	Body      string     `json:"body"`
	Link      string     `json:"link"`
	ReadAt    *time.Time `json:"read_at"`
	CreatedAt time.Time  `json:"created_at"`
}

func notificationDTO(n notify.Notification) NotificationDTO {
	return NotificationDTO{ID: n.ID, Kind: n.Kind, Title: n.Title, Body: n.Body, Link: text.Val(n.Link), ReadAt: n.ReadAt, CreatedAt: n.CreatedAt}
}

// Notifications godoc
//
//	@Summary	Minhas notificações
//	@Tags		notificações
//	@Security	BearerAuth
//	@Param		unread	query		bool	false	"só não lidas"
//	@Success	200		{object}	Paged[NotificationDTO]
//	@Router		/notifications [get]
func (h *PlatformHandler) Notifications(c *gin.Context) {
	p := page(c)
	items, total, err := h.notify.List(c.Request.Context(), middleware.Actor(c), c.Query("unread") == "true", p)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, paged(mapSlice(items, notificationDTO), total, p))
}

// UnreadCount godoc
//
//	@Summary	Quantidade de notificações não lidas
//	@Tags		notificações
//	@Security	BearerAuth
//	@Success	200	{object}	map[string]int64
//	@Router		/notifications/unread-count [get]
func (h *PlatformHandler) UnreadCount(c *gin.Context) {
	n, err := h.notify.UnreadCount(c.Request.Context(), middleware.Actor(c))
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"unread": n})
}

type ReadRequest struct {
	IDs []uuid.UUID `json:"ids"`
	All bool        `json:"all"`
}

// MarkRead godoc
//
//	@Summary	Marca notificações como lidas
//	@Tags		notificações
//	@Security	BearerAuth
//	@Param		body	body	ReadRequest	true	"ids ou all=true"
//	@Success	204
//	@Router		/notifications/read [post]
func (h *PlatformHandler) MarkRead(c *gin.Context) {
	var req ReadRequest
	if !bind(c, &req) {
		return
	}
	actor := middleware.Actor(c)
	var err error
	if req.All {
		err = h.notify.MarkAllRead(c.Request.Context(), actor)
	} else {
		err = h.notify.MarkRead(c.Request.Context(), actor, req.IDs)
	}
	if err != nil {
		fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// ListUsers godoc
//
//	@Summary	Usuários da plataforma (admin)
//	@Tags		admin
//	@Security	BearerAuth
//	@Param		role	query		string	false	"admin, contractor, freelancer"
//	@Param		status	query		string	false	"active, suspended"
//	@Param		q		query		string	false	"nome ou e-mail"
//	@Success	200		{object}	Paged[UserDTO]
//	@Router		/admin/users [get]
func (h *PlatformHandler) ListUsers(c *gin.Context) {
	p := page(c)
	items, total, err := h.users.ListUsers(c.Request.Context(), identity.UserFilter{Role: c.Query("role"),
		Status: c.Query("status"), Query: c.Query("q"), Page: p})
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, paged(mapSlice(items, userDTO), total, p))
}

type UserStatusRequest struct {
	Status string `json:"status" binding:"required,oneof=active suspended"`
	Reason string `json:"reason" binding:"required,min=5,max=500"`
}

// SetUserStatus godoc
//
//	@Summary	Suspende ou reativa usuário (admin)
//	@Tags		admin
//	@Security	BearerAuth
//	@Param		id		path		string				true	"id"
//	@Param		body	body		UserStatusRequest	true	"status"
//	@Success	200		{object}	UserDTO
//	@Router		/admin/users/{id}/status [post]
func (h *PlatformHandler) SetUserStatus(c *gin.Context) {
	id, ok := paramUUID(c, "id")
	var req UserStatusRequest
	if !ok || !bind(c, &req) {
		return
	}
	u, err := h.users.SetUserStatus(c.Request.Context(), middleware.Actor(c), id, req.Status, req.Reason)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, userDTO(*u))
}
