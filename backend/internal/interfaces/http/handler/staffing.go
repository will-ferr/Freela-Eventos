package handler

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	appst "github.com/will-ferr/Freela-Eventos/backend/internal/application/staffing"
	"github.com/will-ferr/Freela-Eventos/backend/internal/domain/staffing"
	"github.com/will-ferr/Freela-Eventos/backend/internal/domain/text"
	"github.com/will-ferr/Freela-Eventos/backend/internal/interfaces/http/middleware"
)

type StaffingHandler struct{ svc *appst.Service }

func NewStaffingHandler(svc *appst.Service) *StaffingHandler { return &StaffingHandler{svc: svc} }

type ReasonRequest struct {
	Reason string `json:"reason" binding:"required,min=5,max=500"`
}

// ======================= EVENTOS =======================

type EventRequest struct {
	EstablishmentID uuid.UUID `json:"establishment_id" binding:"required"`
	Name            string    `json:"name" binding:"required,min=2,max=160"`
	Description     string    `json:"description" binding:"max=4000"`
	StartsAt        time.Time `json:"starts_at" binding:"required"`
	EndsAt          time.Time `json:"ends_at" binding:"required"`
}

type EventDTO struct {
	ID              uuid.UUID `json:"id"`
	EstablishmentID uuid.UUID `json:"establishment_id"`
	Name            string    `json:"name"`
	Description     string    `json:"description"`
	StartsAt        time.Time `json:"starts_at"`
	EndsAt          time.Time `json:"ends_at"`
	Status          string    `json:"status"`
	CancelReason    string    `json:"cancel_reason,omitempty"`
	CreatedAt       time.Time `json:"created_at"`
}

// EventListItemDTO é o evento com o resumo da equipe (listagem).
type EventListItemDTO struct {
	EventDTO
	EstablishmentName   string `json:"establishment_name"`
	Slots               int    `json:"slots"`
	FilledSlots         int    `json:"filled_slots"`
	PendingApplications int    `json:"pending_applications"`
}

func eventListItemDTO(e staffing.EventSummary) EventListItemDTO {
	return EventListItemDTO{EventDTO: eventDTO(e.Event), EstablishmentName: e.EstablishmentName, Slots: e.Slots,
		FilledSlots: e.FilledSlots, PendingApplications: e.PendingApplications}
}

func eventDTO(e staffing.Event) EventDTO {
	return EventDTO{ID: e.ID, EstablishmentID: e.EstablishmentID, Name: e.Name, Description: text.Val(e.Description),
		StartsAt: e.StartsAt, EndsAt: e.EndsAt, Status: e.Status, CancelReason: text.Val(e.CancelReason), CreatedAt: e.CreatedAt}
}

func (r EventRequest) input() appst.EventInput {
	return appst.EventInput{EstablishmentID: r.EstablishmentID, Name: r.Name, Description: r.Description, StartsAt: r.StartsAt, EndsAt: r.EndsAt}
}

// ListEvents godoc
//
//	@Summary	Eventos do contratante (admin vê todos)
//	@Tags		eventos
//	@Security	BearerAuth
//	@Param		establishment_id	query		string	false	"filtrar por estabelecimento"
//	@Param		when				query		string	false	"upcoming (ainda não terminou) ou past"
//	@Success	200					{object}	Paged[EventListItemDTO]
//	@Router		/events [get]
func (h *StaffingHandler) ListEvents(c *gin.Context) {
	p := page(c)
	items, total, err := h.svc.ListEvents(c.Request.Context(), middleware.Actor(c), queryUUID(c, "establishment_id"), c.Query("when"), p)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, paged(mapSlice(items, eventListItemDTO), total, p))
}

// CreateEvent godoc
//
//	@Summary	Cria evento
//	@Tags		eventos
//	@Security	BearerAuth
//	@Param		body	body		EventRequest	true	"dados"
//	@Success	201		{object}	EventDTO
//	@Router		/events [post]
func (h *StaffingHandler) CreateEvent(c *gin.Context) {
	var req EventRequest
	if !bind(c, &req) {
		return
	}
	e, err := h.svc.CreateEvent(c.Request.Context(), middleware.Actor(c), req.input())
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusCreated, eventDTO(*e))
}

type EventDetailDTO struct {
	Event         EventDTO         `json:"event"`
	Opportunities []OpportunityDTO `json:"opportunities"`
}

// GetEvent godoc
//
//	@Summary	Evento com suas vagas
//	@Tags		eventos
//	@Security	BearerAuth
//	@Param		id	path		string	true	"id"
//	@Success	200	{object}	EventDetailDTO
//	@Router		/events/{id} [get]
func (h *StaffingHandler) GetEvent(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	d, err := h.svc.GetEvent(c.Request.Context(), middleware.Actor(c), id)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, EventDetailDTO{Event: eventDTO(d.Event), Opportunities: mapSlice(d.Opportunities, opportunityDTO)})
}

// UpdateEvent godoc
//
//	@Summary	Edita evento agendado
//	@Tags		eventos
//	@Security	BearerAuth
//	@Param		id		path		string			true	"id"
//	@Param		body	body		EventRequest	true	"dados"
//	@Success	200		{object}	EventDTO
//	@Router		/events/{id} [put]
func (h *StaffingHandler) UpdateEvent(c *gin.Context) {
	id, ok := paramID(c)
	var req EventRequest
	if !ok || !bind(c, &req) {
		return
	}
	e, err := h.svc.UpdateEvent(c.Request.Context(), middleware.Actor(c), id, req.input())
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, eventDTO(*e))
}

// CancelEvent godoc
//
//	@Summary		Cancela evento
//	@Description	Cancela em cascata vagas, candidaturas pendentes e escalas, notificando os envolvidos. Nada é apagado.
//	@Tags			eventos
//	@Security		BearerAuth
//	@Param			id		path	string			true	"id"
//	@Param			body	body	ReasonRequest	true	"motivo"
//	@Success		204
//	@Router			/events/{id}/cancel [post]
func (h *StaffingHandler) CancelEvent(c *gin.Context) {
	id, ok := paramID(c)
	var req ReasonRequest
	if !ok || !bind(c, &req) {
		return
	}
	if err := h.svc.CancelEvent(c.Request.Context(), middleware.Actor(c), id, req.Reason); err != nil {
		fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// StartEvent godoc
//
//	@Summary	Inicia o evento (a partir de 1h antes)
//	@Tags		eventos
//	@Security	BearerAuth
//	@Param		id	path		string	true	"id"
//	@Success	200	{object}	EventDTO
//	@Router		/events/{id}/start [post]
func (h *StaffingHandler) StartEvent(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	e, err := h.svc.StartEvent(c.Request.Context(), middleware.Actor(c), id)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, eventDTO(*e))
}

// CompleteEvent godoc
//
//	@Summary		Conclui o evento
//	@Description	Quem teve presença confirmada conclui o trabalho; os demais ficam como não compareceu.
//	@Tags			eventos
//	@Security		BearerAuth
//	@Param			id	path		string	true	"id"
//	@Success		200	{object}	EventDTO
//	@Router			/events/{id}/complete [post]
func (h *StaffingHandler) CompleteEvent(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	e, err := h.svc.CompleteEvent(c.Request.Context(), middleware.Actor(c), id)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, eventDTO(*e))
}

// Roster godoc
//
//	@Summary	Escala do evento (com presença)
//	@Tags		escala
//	@Security	BearerAuth
//	@Param		id	path	string	true	"id"
//	@Success	200	{array}	ScheduleItemDTO
//	@Router		/events/{id}/roster [get]
func (h *StaffingHandler) Roster(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	items, err := h.svc.Roster(c.Request.Context(), middleware.Actor(c), id)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, mapSlice(items, scheduleDTO))
}

// ======================= VAGAS =======================

type OpportunityRequest struct {
	EventID             uuid.UUID  `json:"event_id" binding:"required"`
	CategoryID          uuid.UUID  `json:"category_id" binding:"required"`
	Title               string     `json:"title" binding:"required,min=3,max=160"`
	Description         string     `json:"description" binding:"required,max=4000"`
	Requirements        string     `json:"requirements" binding:"max=2000"`
	AdditionalInfo      string     `json:"additional_info" binding:"max=2000"`
	Slots               int        `json:"slots" binding:"required,gte=1,lte=500"`
	PayAmountCents      int64      `json:"pay_amount_cents" binding:"gte=0"`
	PayType             string     `json:"pay_type" binding:"required,oneof=hourly daily fixed"`
	StartsAt            *time.Time `json:"starts_at"`
	EndsAt              *time.Time `json:"ends_at"`
	ApplicationDeadline *time.Time `json:"application_deadline"`
}

func (r OpportunityRequest) input() appst.OpportunityInput {
	return appst.OpportunityInput{EventID: r.EventID, CategoryID: r.CategoryID, Title: r.Title, Description: r.Description,
		Requirements: r.Requirements, Additional: r.AdditionalInfo, Slots: r.Slots, PayAmountCents: r.PayAmountCents,
		PayType: r.PayType, StartsAt: r.StartsAt, EndsAt: r.EndsAt, ApplicationDeadline: r.ApplicationDeadline}
}

type OpportunityDTO struct {
	ID                  uuid.UUID `json:"id"`
	EventID             uuid.UUID `json:"event_id"`
	EventName           string    `json:"event_name"`
	EstablishmentID     uuid.UUID `json:"establishment_id"`
	EstablishmentName   string    `json:"establishment_name"`
	Address             string    `json:"address"`
	City                string    `json:"city"`
	State               string    `json:"state"`
	CategoryID          uuid.UUID `json:"category_id"`
	CategoryName        string    `json:"category_name"`
	Title               string    `json:"title"`
	Description         string    `json:"description"`
	Requirements        string    `json:"requirements"`
	AdditionalInfo      string    `json:"additional_info"`
	Slots               int       `json:"slots"`
	FilledSlots         int       `json:"filled_slots"`
	PendingApplications int       `json:"pending_applications"`
	PayAmountCents      int64     `json:"pay_amount_cents"`
	PayType             string    `json:"pay_type"`
	EstimatedPayCents   int64     `json:"estimated_pay_cents"`
	StartsAt            time.Time `json:"starts_at"`
	EndsAt              time.Time `json:"ends_at"`
	ApplicationDeadline time.Time `json:"application_deadline"`
	Status              string    `json:"status"`
	CancelReason        string    `json:"cancel_reason,omitempty"`
}

func opportunityDTO(v staffing.OpportunityView) OpportunityDTO {
	addr := v.Street
	if n := text.Val(v.Number); n != "" {
		addr += ", " + n
	}
	if d := text.Val(v.District); d != "" {
		addr += " — " + d
	}
	return OpportunityDTO{ID: v.ID, EventID: v.EventID, EventName: v.EventName, EstablishmentID: v.EstablishmentID,
		EstablishmentName: v.EstablishmentName, Address: addr, City: v.City, State: v.State, CategoryID: v.CategoryID,
		CategoryName: v.CategoryName, Title: v.Title, Description: v.Description, Requirements: text.Val(v.Requirements),
		AdditionalInfo: text.Val(v.AdditionalInfo), Slots: v.Slots, FilledSlots: v.FilledSlots,
		PendingApplications: v.ApplicationsCount, PayAmountCents: v.PayAmountCents, PayType: v.PayType,
		EstimatedPayCents: staffing.EstimatedPayCents(v.PayType, v.PayAmountCents, v.StartsAt, v.EndsAt),
		StartsAt:          v.StartsAt, EndsAt: v.EndsAt, ApplicationDeadline: v.ApplicationDeadline, Status: v.Status,
		CancelReason: text.Val(v.CancelReason)}
}

// SearchOpportunities godoc
//
//	@Summary		Busca de vagas
//	@Description	Freelancers veem só vagas abertas dentro do prazo. fits_availability=true filtra pela disponibilidade cadastrada.
//	@Tags			vagas
//	@Security		BearerAuth
//	@Param			state				query		string	false	"UF"
//	@Param			city				query		string	false	"cidade"
//	@Param			category_id			query		string	false	"função"
//	@Param			from				query		string	false	"a partir de (AAAA-MM-DD ou RFC3339)"
//	@Param			to					query		string	false	"até"
//	@Param			min_pay_cents		query		int		false	"remuneração mínima (centavos)"
//	@Param			pay_type			query		string	false	"hourly, daily ou fixed"
//	@Param			fits_availability	query		bool	false	"só turnos dentro da minha disponibilidade"
//	@Success		200					{object}	Paged[OpportunityDTO]
//	@Router			/opportunities [get]
func (h *StaffingHandler) SearchOpportunities(c *gin.Context) {
	p := page(c)
	minPay, _ := strconv.ParseInt(c.Query("min_pay_cents"), 10, 64)
	in := appst.SearchInput{OpportunitySearch: staffing.OpportunitySearch{
		State: c.Query("state"), City: c.Query("city"), CategoryID: queryUUID(c, "category_id"),
		From: queryTime(c, "from"), To: queryTime(c, "to"), MinPayCents: minPay, PayType: c.Query("pay_type"),
		EstablishmentID: queryUUID(c, "establishment_id"), Page: p,
	}, FitsMyAvailability: c.Query("fits_availability") == "true"}
	actor := middleware.Actor(c)
	if actor.Role == "contractor" && in.EstablishmentID == nil {
		// Contratante usa a busca para ver as próprias vagas: o filtro por dono é obrigatório.
		fail(c, invalidField("establishment_id", "informe o estabelecimento"))
		return
	}
	items, total, err := h.svc.Search(c.Request.Context(), actor, in)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, paged(mapSlice(items, opportunityDTO), total, p))
}

type OpportunityDetailDTO struct {
	Opportunity   OpportunityDTO  `json:"opportunity"`
	MyApplication *ApplicationDTO `json:"my_application"`
}

// GetOpportunity godoc
//
//	@Summary	Detalhe da vaga
//	@Tags		vagas
//	@Security	BearerAuth
//	@Param		id	path		string	true	"id"
//	@Success	200	{object}	OpportunityDetailDTO
//	@Router		/opportunities/{id} [get]
func (h *StaffingHandler) GetOpportunity(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	d, err := h.svc.GetOpportunity(c.Request.Context(), middleware.Actor(c), id)
	if err != nil {
		fail(c, err)
		return
	}
	out := OpportunityDetailDTO{Opportunity: opportunityDTO(d.View)}
	if d.MyApplication != nil {
		a := applicationDTO(staffing.ApplicationView{Application: *d.MyApplication})
		out.MyApplication = &a
	}
	c.JSON(http.StatusOK, out)
}

// CreateOpportunity godoc
//
//	@Summary	Publica vaga em um evento
//	@Tags		vagas
//	@Security	BearerAuth
//	@Param		body	body		OpportunityRequest	true	"dados"
//	@Success	201		{object}	OpportunityDTO
//	@Router		/opportunities [post]
func (h *StaffingHandler) CreateOpportunity(c *gin.Context) {
	var req OpportunityRequest
	if !bind(c, &req) {
		return
	}
	v, err := h.svc.CreateOpportunity(c.Request.Context(), middleware.Actor(c), req.input())
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusCreated, opportunityDTO(*v))
}

// UpdateOpportunity godoc
//
//	@Summary	Edita vaga
//	@Tags		vagas
//	@Security	BearerAuth
//	@Param		id		path		string				true	"id"
//	@Param		body	body		OpportunityRequest	true	"dados"
//	@Success	200		{object}	OpportunityDTO
//	@Router		/opportunities/{id} [put]
func (h *StaffingHandler) UpdateOpportunity(c *gin.Context) {
	id, ok := paramID(c)
	var req OpportunityRequest
	if !ok || !bind(c, &req) {
		return
	}
	v, err := h.svc.UpdateOpportunity(c.Request.Context(), middleware.Actor(c), id, req.input())
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, opportunityDTO(*v))
}

// CancelOpportunity godoc
//
//	@Summary	Cancela vaga
//	@Tags		vagas
//	@Security	BearerAuth
//	@Param		id		path	string			true	"id"
//	@Param		body	body	ReasonRequest	true	"motivo"
//	@Success	204
//	@Router		/opportunities/{id}/cancel [post]
func (h *StaffingHandler) CancelOpportunity(c *gin.Context) {
	id, ok := paramID(c)
	var req ReasonRequest
	if !ok || !bind(c, &req) {
		return
	}
	if err := h.svc.CancelOpportunity(c.Request.Context(), middleware.Actor(c), id, req.Reason); err != nil {
		fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// ======================= CANDIDATURAS =======================

type ApplicationDTO struct {
	ID                uuid.UUID  `json:"id"`
	OpportunityID     uuid.UUID  `json:"opportunity_id"`
	FreelancerID      uuid.UUID  `json:"freelancer_id"`
	FreelancerName    string     `json:"freelancer_name,omitempty"`
	FreelancerCity    string     `json:"freelancer_city,omitempty"`
	FreelancerRating  float64    `json:"freelancer_rating"`
	FreelancerReviews int        `json:"freelancer_reviews"`
	OpportunityTitle  string     `json:"opportunity_title,omitempty"`
	EventName         string     `json:"event_name,omitempty"`
	StartsAt          *time.Time `json:"starts_at,omitempty"`
	EndsAt            *time.Time `json:"ends_at,omitempty"`
	OpportunityStatus string     `json:"opportunity_status,omitempty"`
	Status            string     `json:"status"`
	Message           string     `json:"message"`
	DecisionNote      string     `json:"decision_note,omitempty"`
	DecidedAt         *time.Time `json:"decided_at,omitempty"`
	CreatedAt         time.Time  `json:"created_at"`
}

func applicationDTO(a staffing.ApplicationView) ApplicationDTO {
	d := ApplicationDTO{ID: a.ID, OpportunityID: a.OpportunityID, FreelancerID: a.FreelancerID, FreelancerName: a.FreelancerName,
		FreelancerCity: text.Val(a.FreelancerCity), FreelancerRating: a.FreelancerRating, FreelancerReviews: a.FreelancerReviews,
		OpportunityTitle: a.OpportunityTitle, EventName: a.EventName, OpportunityStatus: a.OpportunityStatus,
		Status: a.Status, Message: text.Val(a.Message), DecisionNote: text.Val(a.DecisionNote), DecidedAt: a.DecidedAt, CreatedAt: a.CreatedAt}
	if !a.StartsAt.IsZero() {
		d.StartsAt, d.EndsAt = &a.StartsAt, &a.EndsAt
	}
	return d
}

type ApplyRequest struct {
	Message string `json:"message" binding:"max=1000"`
}

// Apply godoc
//
//	@Summary	Candidata-se à vaga
//	@Tags		candidaturas
//	@Security	BearerAuth
//	@Param		id		path		string			true	"id da vaga"
//	@Param		body	body		ApplyRequest	false	"mensagem"
//	@Success	201		{object}	ApplicationDTO
//	@Failure	409		{object}	response.ErrorBody	"já candidatado ou conflito de horário"
//	@Router		/opportunities/{id}/applications [post]
func (h *StaffingHandler) Apply(c *gin.Context) {
	id, ok := paramID(c)
	var req ApplyRequest
	if !ok || !bind(c, &req) {
		return
	}
	a, err := h.svc.Apply(c.Request.Context(), middleware.Actor(c), id, req.Message)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusCreated, applicationDTO(staffing.ApplicationView{Application: *a}))
}

// OpportunityApplications godoc
//
//	@Summary	Candidatos da vaga
//	@Tags		candidaturas
//	@Security	BearerAuth
//	@Param		id		path	string	true	"id da vaga"
//	@Param		status	query	string	false	"pending, approved, rejected…"
//	@Success	200		{array}	ApplicationDTO
//	@Router		/opportunities/{id}/applications [get]
func (h *StaffingHandler) OpportunityApplications(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	items, err := h.svc.OpportunityApplications(c.Request.Context(), middleware.Actor(c), id, c.Query("status"))
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, mapSlice(items, applicationDTO))
}

// MyApplications godoc
//
//	@Summary	Minhas candidaturas
//	@Tags		candidaturas
//	@Security	BearerAuth
//	@Success	200	{object}	Paged[ApplicationDTO]
//	@Router		/me/applications [get]
func (h *StaffingHandler) MyApplications(c *gin.Context) {
	p := page(c)
	items, total, err := h.svc.MyApplications(c.Request.Context(), middleware.Actor(c), p)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, paged(mapSlice(items, applicationDTO), total, p))
}

type DecisionRequest struct {
	Note string `json:"note" binding:"max=500"`
}

// Approve godoc
//
//	@Summary		Aprova candidatura
//	@Description	Confere vagas disponíveis e conflito de horário; o freelancer entra na escala.
//	@Tags			candidaturas
//	@Security		BearerAuth
//	@Param			id		path		string			true	"id da candidatura"
//	@Param			body	body		DecisionRequest	false	"observação"
//	@Success		200		{object}	WorkerDTO
//	@Failure		409		{object}	response.ErrorBody	"conflito de horário"
//	@Failure		422		{object}	response.ErrorBody	"sem vagas"
//	@Router			/applications/{id}/approve [post]
func (h *StaffingHandler) Approve(c *gin.Context) {
	id, ok := paramID(c)
	var req DecisionRequest
	if !ok || !bind(c, &req) {
		return
	}
	w, err := h.svc.Approve(c.Request.Context(), middleware.Actor(c), id, req.Note)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, WorkerDTO{ID: w.ID, ApplicationID: w.ApplicationID, OpportunityID: w.OpportunityID,
		FreelancerID: w.FreelancerID, StartsAt: w.StartsAt, EndsAt: w.EndsAt, Status: w.Status})
}

// Reject godoc
//
//	@Summary	Recusa candidatura
//	@Tags		candidaturas
//	@Security	BearerAuth
//	@Param		id		path	string			true	"id da candidatura"
//	@Param		body	body	DecisionRequest	false	"observação"
//	@Success	204
//	@Router		/applications/{id}/reject [post]
func (h *StaffingHandler) Reject(c *gin.Context) {
	id, ok := paramID(c)
	var req DecisionRequest
	if !ok || !bind(c, &req) {
		return
	}
	if err := h.svc.Reject(c.Request.Context(), middleware.Actor(c), id, req.Note); err != nil {
		fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// Withdraw godoc
//
//	@Summary	Retira candidatura pendente
//	@Tags		candidaturas
//	@Security	BearerAuth
//	@Param		id	path	string	true	"id da candidatura"
//	@Success	204
//	@Router		/applications/{id}/withdraw [post]
func (h *StaffingHandler) Withdraw(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	if err := h.svc.Withdraw(c.Request.Context(), middleware.Actor(c), id); err != nil {
		fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// ======================= ESCALA E PRESENÇA =======================

type WorkerDTO struct {
	ID            uuid.UUID `json:"id"`
	ApplicationID uuid.UUID `json:"application_id"`
	OpportunityID uuid.UUID `json:"opportunity_id"`
	FreelancerID  uuid.UUID `json:"freelancer_id"`
	StartsAt      time.Time `json:"starts_at"`
	EndsAt        time.Time `json:"ends_at"`
	Status        string    `json:"status"`
}

type ScheduleItemDTO struct {
	WorkerID          uuid.UUID  `json:"worker_id"`
	WorkerStatus      string     `json:"worker_status"`
	FreelancerID      uuid.UUID  `json:"freelancer_id"`
	FreelancerName    string     `json:"freelancer_name"`
	OpportunityID     uuid.UUID  `json:"opportunity_id"`
	OpportunityTitle  string     `json:"opportunity_title"`
	CategoryName      string     `json:"category_name"`
	EventID           uuid.UUID  `json:"event_id"`
	EventName         string     `json:"event_name"`
	EventStatus       string     `json:"event_status"`
	EstablishmentID   uuid.UUID  `json:"establishment_id"`
	EstablishmentName string     `json:"establishment_name"`
	City              string     `json:"city"`
	StartsAt          time.Time  `json:"starts_at"`
	EndsAt            time.Time  `json:"ends_at"`
	PayAmountCents    int64      `json:"pay_amount_cents"`
	PayType           string     `json:"pay_type"`
	EstimatedPayCents int64      `json:"estimated_pay_cents"`
	AttendanceStatus  string     `json:"attendance_status"`
	CheckInAt         *time.Time `json:"check_in_at"`
	CheckOutAt        *time.Time `json:"check_out_at"`
	LateMinutes       int        `json:"late_minutes"`
}

func scheduleDTO(s staffing.ScheduleItem) ScheduleItemDTO {
	return ScheduleItemDTO{WorkerID: s.WorkerID, WorkerStatus: s.WorkerStatus, FreelancerID: s.FreelancerID,
		FreelancerName: s.FreelancerName, OpportunityID: s.OpportunityID, OpportunityTitle: s.OpportunityTitle,
		CategoryName: s.CategoryName, EventID: s.EventID, EventName: s.EventName, EventStatus: s.EventStatus,
		EstablishmentID: s.EstablishmentID, EstablishmentName: s.EstablishmentName, City: s.City, StartsAt: s.StartsAt,
		EndsAt: s.EndsAt, PayAmountCents: s.PayAmountCents, PayType: s.PayType,
		EstimatedPayCents: staffing.EstimatedPayCents(s.PayType, s.PayAmountCents, s.StartsAt, s.EndsAt),
		AttendanceStatus:  s.AttendanceStatus, CheckInAt: s.CheckInAt, CheckOutAt: s.CheckOutAt, LateMinutes: s.LateMinutes}
}

func rangeFromQuery(c *gin.Context) (time.Time, time.Time) {
	now := time.Now().UTC()
	from, to := now.AddDate(0, 0, -7), now.AddDate(0, 0, 60)
	if f := queryTime(c, "from"); f != nil {
		from = *f
	}
	if t := queryTime(c, "to"); t != nil {
		to = *t
	}
	return from, to
}

// Schedule godoc
//
//	@Summary		Agenda
//	@Description	Freelancer: os próprios trabalhos. Contratante: escalas dos seus estabelecimentos.
//	@Tags			escala
//	@Security		BearerAuth
//	@Param			from				query	string	false	"início do intervalo"
//	@Param			to					query	string	false	"fim do intervalo"
//	@Param			establishment_id	query	string	false	"contratante: filtrar por estabelecimento"
//	@Success		200					{array}	ScheduleItemDTO
//	@Router			/schedule [get]
func (h *StaffingHandler) Schedule(c *gin.Context) {
	from, to := rangeFromQuery(c)
	actor := middleware.Actor(c)
	var items []staffing.ScheduleItem
	var err error
	if actor.Role == "freelancer" {
		items, err = h.svc.MySchedule(c.Request.Context(), actor, from, to)
	} else {
		items, err = h.svc.ContractorSchedule(c.Request.Context(), actor, from, to, queryUUID(c, "establishment_id"))
	}
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, mapSlice(items, scheduleDTO))
}

// CancelWorker godoc
//
//	@Summary		Cancela participação na escala
//	@Description	Contratante: a qualquer momento antes da conclusão. Freelancer: até 12h antes do turno.
//	@Tags			escala
//	@Security		BearerAuth
//	@Param			id		path	string			true	"id da escala"
//	@Param			body	body	ReasonRequest	true	"motivo"
//	@Success		204
//	@Router			/workers/{id}/cancel [post]
func (h *StaffingHandler) CancelWorker(c *gin.Context) {
	id, ok := paramID(c)
	var req ReasonRequest
	if !ok || !bind(c, &req) {
		return
	}
	if err := h.svc.CancelWorker(c.Request.Context(), middleware.Actor(c), id, req.Reason); err != nil {
		fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

type AttendanceDTO struct {
	Status      string     `json:"status"`
	CheckInAt   *time.Time `json:"check_in_at"`
	CheckOutAt  *time.Time `json:"check_out_at"`
	LateMinutes int        `json:"late_minutes"`
	Method      string     `json:"method"`
	ConfirmedAt *time.Time `json:"confirmed_at"`
	Notes       string     `json:"notes"`
}

func attendanceDTO(a staffing.Attendance) AttendanceDTO {
	return AttendanceDTO{Status: a.Status, CheckInAt: a.CheckInAt, CheckOutAt: a.CheckOutAt, LateMinutes: a.LateMinutes,
		Method: a.Method, ConfirmedAt: a.ConfirmedAt, Notes: text.Val(a.Notes)}
}

type CheckInRequest struct {
	Latitude  *float64 `json:"latitude"`
	Longitude *float64 `json:"longitude"`
}

// CheckIn godoc
//
//	@Summary		Check-in do freelancer
//	@Description	Aberto de 1h antes do início até o fim do turno. Coordenadas são opcionais (preparado para geolocalização).
//	@Tags			presença
//	@Security		BearerAuth
//	@Param			id		path		string			true	"id da escala"
//	@Param			body	body		CheckInRequest	false	"localização"
//	@Success		200		{object}	AttendanceDTO
//	@Router			/workers/{id}/check-in [post]
func (h *StaffingHandler) CheckIn(c *gin.Context) {
	id, ok := paramID(c)
	var req CheckInRequest
	if !ok || !bind(c, &req) {
		return
	}
	a, err := h.svc.CheckIn(c.Request.Context(), middleware.Actor(c), id, appst.CheckInput{Latitude: req.Latitude, Longitude: req.Longitude})
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, attendanceDTO(*a))
}

// CheckOut godoc
//
//	@Summary	Check-out do freelancer
//	@Tags		presença
//	@Security	BearerAuth
//	@Param		id	path		string	true	"id da escala"
//	@Success	200	{object}	AttendanceDTO
//	@Router		/workers/{id}/check-out [post]
func (h *StaffingHandler) CheckOut(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	a, err := h.svc.CheckOut(c.Request.Context(), middleware.Actor(c), id)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, attendanceDTO(*a))
}

type ConfirmAttendanceRequest struct {
	Status     string     `json:"status" binding:"required,oneof=present late absent"`
	CheckInAt  *time.Time `json:"check_in_at"`
	CheckOutAt *time.Time `json:"check_out_at"`
	Notes      string     `json:"notes" binding:"max=1000"`
}

// ConfirmAttendance godoc
//
//	@Summary	Contratante confirma ou corrige a presença
//	@Tags		presença
//	@Security	BearerAuth
//	@Param		id		path		string						true	"id da escala"
//	@Param		body	body		ConfirmAttendanceRequest	true	"presença"
//	@Success	200		{object}	AttendanceDTO
//	@Router		/workers/{id}/attendance [put]
func (h *StaffingHandler) ConfirmAttendance(c *gin.Context) {
	id, ok := paramID(c)
	var req ConfirmAttendanceRequest
	if !ok || !bind(c, &req) {
		return
	}
	a, err := h.svc.ConfirmAttendance(c.Request.Context(), middleware.Actor(c), id, appst.ConfirmInput{Status: req.Status,
		CheckInAt: req.CheckInAt, CheckOutAt: req.CheckOutAt, Notes: req.Notes})
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, attendanceDTO(*a))
}
