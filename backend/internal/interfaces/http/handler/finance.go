package handler

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	appfin "github.com/will-ferr/Freela-Eventos/backend/internal/application/finance"
	"github.com/will-ferr/Freela-Eventos/backend/internal/domain/finance"
	"github.com/will-ferr/Freela-Eventos/backend/internal/domain/text"
	"github.com/will-ferr/Freela-Eventos/backend/internal/interfaces/http/middleware"
)

type FinanceHandler struct{ svc *appfin.Service }

func NewFinanceHandler(svc *appfin.Service) *FinanceHandler { return &FinanceHandler{svc: svc} }

type PaymentRequest struct {
	WorkerID    uuid.UUID `json:"worker_id" binding:"required"`
	AmountCents int64     `json:"amount_cents" binding:"gte=0"`
	Method      string    `json:"method"`
	DueDate     string    `json:"due_date"`
	Notes       string    `json:"notes" binding:"max=1000"`
	Paid        bool      `json:"paid"`
}

type PaymentDTO struct {
	ID               uuid.UUID  `json:"id"`
	WorkerID         uuid.UUID  `json:"worker_id"`
	AmountCents      int64      `json:"amount_cents"`
	Status           string     `json:"status"`
	Method           string     `json:"method"`
	DueDate          string     `json:"due_date,omitempty"`
	PaidAt           *time.Time `json:"paid_at"`
	Notes            string     `json:"notes"`
	FreelancerID     *uuid.UUID `json:"freelancer_id,omitempty"`
	FreelancerName   string     `json:"freelancer_name,omitempty"`
	EventID          *uuid.UUID `json:"event_id,omitempty"`
	EventName        string     `json:"event_name,omitempty"`
	OpportunityTitle string     `json:"opportunity_title,omitempty"`
	WorkStartsAt     *time.Time `json:"work_starts_at,omitempty"`
	CreatedAt        time.Time  `json:"created_at"`
}

func paymentDTO(p finance.Payment) PaymentDTO {
	d := PaymentDTO{ID: p.ID, WorkerID: p.EventWorkerID, AmountCents: p.AmountCents, Status: p.Status, Method: text.Val(p.Method),
		PaidAt: p.PaidAt, Notes: text.Val(p.Notes), CreatedAt: p.CreatedAt}
	if p.DueDate != nil {
		d.DueDate = p.DueDate.Format("2006-01-02")
	}
	return d
}

func paymentViewDTO(v finance.PaymentView) PaymentDTO {
	d := paymentDTO(v.Payment)
	d.FreelancerID, d.FreelancerName, d.EventID, d.EventName = &v.FreelancerID, v.FreelancerName, &v.EventID, v.EventName
	d.OpportunityTitle, d.WorkStartsAt = v.OpportunityTitle, &v.WorkStartsAt
	return d
}

// RegisterPayment godoc
//
//	@Summary		Registra pagamento de um trabalho
//	@Description	amount_cents=0 usa o valor calculado pela remuneração da vaga. paid=true já registra como pago.
//	@Tags			financeiro
//	@Security		BearerAuth
//	@Param			body	body		PaymentRequest	true	"pagamento"
//	@Success		201		{object}	PaymentDTO
//	@Router			/payments [post]
func (h *FinanceHandler) RegisterPayment(c *gin.Context) {
	var req PaymentRequest
	if !bind(c, &req) {
		return
	}
	var due *time.Time
	if req.DueDate != "" {
		t, err := time.Parse("2006-01-02", req.DueDate)
		if err != nil {
			fail(c, invalidField("due_date", "use AAAA-MM-DD"))
			return
		}
		due = &t
	}
	p, err := h.svc.RegisterPayment(c.Request.Context(), middleware.Actor(c), appfin.PaymentInput{WorkerID: req.WorkerID,
		AmountCents: req.AmountCents, Method: req.Method, DueDate: due, Notes: req.Notes, Paid: req.Paid})
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusCreated, paymentDTO(*p))
}

type PayRequest struct {
	Method string `json:"method"`
}

// MarkPaid godoc
//
//	@Summary	Marca pagamento como pago
//	@Tags		financeiro
//	@Security	BearerAuth
//	@Param		id		path		string		true	"id"
//	@Param		body	body		PayRequest	false	"forma de pagamento"
//	@Success	200		{object}	PaymentDTO
//	@Router		/payments/{id}/pay [post]
func (h *FinanceHandler) MarkPaid(c *gin.Context) {
	id, ok := paramUUID(c, "id")
	var req PayRequest
	if !ok || !bind(c, &req) {
		return
	}
	p, err := h.svc.MarkPaid(c.Request.Context(), middleware.Actor(c), id, req.Method)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, paymentDTO(*p))
}

// CancelPayment godoc
//
//	@Summary	Cancela pagamento pendente (mantém histórico)
//	@Tags		financeiro
//	@Security	BearerAuth
//	@Param		id		path	string			true	"id"
//	@Param		body	body	ReasonRequest	true	"motivo"
//	@Success	204
//	@Router		/payments/{id}/cancel [post]
func (h *FinanceHandler) CancelPayment(c *gin.Context) {
	id, ok := paramUUID(c, "id")
	var req ReasonRequest
	if !ok || !bind(c, &req) {
		return
	}
	if err := h.svc.CancelPayment(c.Request.Context(), middleware.Actor(c), id, req.Reason); err != nil {
		fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// ListPayments godoc
//
//	@Summary	Histórico de pagamentos (escopo do usuário)
//	@Tags		financeiro
//	@Security	BearerAuth
//	@Param		status		query		string	false	"pending, paid, cancelled"
//	@Param		event_id	query		string	false	"evento"
//	@Param		from		query		string	false	"início"
//	@Param		to			query		string	false	"fim"
//	@Success	200			{object}	Paged[PaymentDTO]
//	@Router		/payments [get]
func (h *FinanceHandler) ListPayments(c *gin.Context) {
	p := page(c)
	items, total, err := h.svc.ListPayments(c.Request.Context(), middleware.Actor(c), finance.PaymentFilter{
		Status: c.Query("status"), EventID: queryUUID(c, "event_id"), From: queryTime(c, "from"), To: queryTime(c, "to"), Page: p})
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, paged(mapSlice(items, paymentViewDTO), total, p))
}

type GroupDTO struct {
	Key          string `json:"key"`
	Label        string `json:"label"`
	PaidCents    int64  `json:"paid_cents"`
	PendingCents int64  `json:"pending_cents"`
}

type ReportDTO struct {
	PaidCents    int64      `json:"paid_cents"`
	PendingCents int64      `json:"pending_cents"`
	PaidCount    int        `json:"paid_count"`
	PendingCount int        `json:"pending_count"`
	ByEvent      []GroupDTO `json:"by_event"`
	ByMonth      []GroupDTO `json:"by_month"`
	ByFreelancer []GroupDTO `json:"by_freelancer,omitempty"`
}

func groupDTO(g finance.GroupTotal) GroupDTO {
	return GroupDTO{Key: g.Key, Label: g.Label, PaidCents: g.PaidCents, PendingCents: g.PendingCents}
}

// Report godoc
//
//	@Summary	Relatório financeiro do período
//	@Tags		financeiro
//	@Security	BearerAuth
//	@Param		from	query		string	false	"início (AAAA-MM-DD)"
//	@Param		to		query		string	false	"fim (AAAA-MM-DD)"
//	@Success	200		{object}	ReportDTO
//	@Router		/finance/report [get]
func (h *FinanceHandler) Report(c *gin.Context) {
	r, err := h.svc.Report(c.Request.Context(), middleware.Actor(c), queryTime(c, "from"), queryTime(c, "to"))
	if err != nil {
		fail(c, err)
		return
	}
	out := ReportDTO{PaidCents: r.Summary.PaidCents, PendingCents: r.Summary.PendingCents, PaidCount: r.Summary.PaidCount,
		PendingCount: r.Summary.PendingCount, ByEvent: mapSlice(r.ByEvent, groupDTO), ByMonth: mapSlice(r.ByMonth, groupDTO)}
	if r.ByFreelancer != nil {
		out.ByFreelancer = mapSlice(r.ByFreelancer, groupDTO)
	}
	c.JSON(http.StatusOK, out)
}

// ---------- avaliações ----------

type ReviewRequest struct {
	WorkerID uuid.UUID `json:"worker_id" binding:"required"`
	Rating   int       `json:"rating" binding:"required,gte=1,lte=5"`
	Comment  string    `json:"comment" binding:"max=1000"`
}

type ReviewDTO struct {
	ID           uuid.UUID `json:"id"`
	WorkerID     uuid.UUID `json:"worker_id"`
	ReviewerID   uuid.UUID `json:"reviewer_id"`
	ReviewerName string    `json:"reviewer_name,omitempty"`
	RevieweeID   uuid.UUID `json:"reviewee_id"`
	EventName    string    `json:"event_name,omitempty"`
	Rating       int       `json:"rating"`
	Comment      string    `json:"comment"`
	CreatedAt    time.Time `json:"created_at"`
}

func reviewDTO(r finance.ReviewView) ReviewDTO {
	return ReviewDTO{ID: r.ID, WorkerID: r.EventWorkerID, ReviewerID: r.ReviewerID, ReviewerName: r.ReviewerName,
		RevieweeID: r.RevieweeID, EventName: r.EventName, Rating: r.Rating, Comment: text.Val(r.Comment), CreatedAt: r.CreatedAt}
}

// CreateReview godoc
//
//	@Summary		Avalia o outro lado de um trabalho concluído
//	@Description	Freelancer avalia o contratante e vice-versa; uma avaliação por direção.
//	@Tags			avaliações
//	@Security		BearerAuth
//	@Param			body	body		ReviewRequest	true	"avaliação"
//	@Success		201		{object}	ReviewDTO
//	@Router			/reviews [post]
func (h *FinanceHandler) CreateReview(c *gin.Context) {
	var req ReviewRequest
	if !bind(c, &req) {
		return
	}
	r, err := h.svc.CreateReview(c.Request.Context(), middleware.Actor(c), req.WorkerID, req.Rating, req.Comment)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusCreated, reviewDTO(finance.ReviewView{Review: *r}))
}

// UserReviews godoc
//
//	@Summary	Avaliações recebidas por um usuário
//	@Tags		avaliações
//	@Security	BearerAuth
//	@Param		id	path		string	true	"id do usuário"
//	@Success	200	{object}	Paged[ReviewDTO]
//	@Router		/users/{id}/reviews [get]
func (h *FinanceHandler) UserReviews(c *gin.Context) {
	id, ok := paramUUID(c, "id")
	if !ok {
		return
	}
	p := page(c)
	items, total, err := h.svc.ReviewsFor(c.Request.Context(), id, p)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, paged(mapSlice(items, reviewDTO), total, p))
}

type PendingReviewDTO struct {
	WorkerID     uuid.UUID `json:"worker_id"`
	EventName    string    `json:"event_name"`
	RevieweeID   uuid.UUID `json:"reviewee_id"`
	RevieweeName string    `json:"reviewee_name"`
	WorkEndedAt  time.Time `json:"work_ended_at"`
}

// PendingReviews godoc
//
//	@Summary	Trabalhos concluídos que ainda posso avaliar
//	@Tags		avaliações
//	@Security	BearerAuth
//	@Success	200	{array}	PendingReviewDTO
//	@Router		/me/pending-reviews [get]
func (h *FinanceHandler) PendingReviews(c *gin.Context) {
	items, err := h.svc.PendingReviews(c.Request.Context(), middleware.Actor(c))
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, mapSlice(items, func(p finance.PendingReview) PendingReviewDTO {
		return PendingReviewDTO{WorkerID: p.WorkerID, EventName: p.EventName, RevieweeID: p.RevieweeID,
			RevieweeName: p.RevieweeName, WorkEndedAt: p.WorkEndedAt}
	}))
}
