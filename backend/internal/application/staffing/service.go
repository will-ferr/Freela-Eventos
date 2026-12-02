// Package staffing implementa eventos, vagas, candidaturas, escala e presença.
package staffing

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	appnotify "github.com/will-ferr/Freela-Eventos/backend/internal/application/notify"
	"github.com/will-ferr/Freela-Eventos/backend/internal/domain/catalog"
	"github.com/will-ferr/Freela-Eventos/backend/internal/domain/notify"
	"github.com/will-ferr/Freela-Eventos/backend/internal/domain/shared"
	domain "github.com/will-ferr/Freela-Eventos/backend/internal/domain/staffing"
	"github.com/will-ferr/Freela-Eventos/backend/internal/domain/text"
)

type Deps struct {
	Tx             shared.Transactor
	Events         domain.EventRepository
	Opportunities  domain.OpportunityRepository
	Applications   domain.ApplicationRepository
	Workers        domain.WorkerRepository
	Attendance     domain.AttendanceRepository
	Establishments catalog.EstablishmentRepository
	Categories     catalog.CategoryRepository
	Freelancers    catalog.FreelancerDataRepository
	Notifier       notify.Notifier
	Audit          notify.Auditor
	Location       *time.Location
	Now            shared.Clock
}

type Service struct{ Deps }

func NewService(d Deps) *Service {
	if d.Now == nil {
		d.Now = shared.SystemClock
	}
	if d.Location == nil {
		d.Location, _ = time.LoadLocation("America/Sao_Paulo")
	}
	return &Service{d}
}

func invalid(field, msg string) error {
	return shared.NewValidation("VALIDATION_ERROR", "Dados inválidos.", shared.FieldError{Field: field, Message: msg})
}

var errNotFoundForActor = domain.ErrEventNotFound

func fmtWhen(t time.Time, loc *time.Location) string { return t.In(loc).Format("02/01 15:04") }

// ownEvent garante que o evento pertence ao contratante (admin acessa todos).
func (s *Service) ownEvent(ctx context.Context, actor shared.Actor, eventID uuid.UUID) (*domain.Event, error) {
	ev, err := s.Events.ByID(ctx, eventID)
	if err != nil {
		return nil, err
	}
	if actor.IsAdmin() {
		return ev, nil
	}
	owner, err := s.Events.ContractorOf(ctx, eventID)
	if err != nil {
		return nil, err
	}
	if owner != actor.UserID {
		return nil, errNotFoundForActor // não revela a existência do recurso
	}
	return ev, nil
}

func (s *Service) ownOpportunity(ctx context.Context, actor shared.Actor, oppID uuid.UUID, lock bool) (*domain.Opportunity, *domain.Event, error) {
	var o *domain.Opportunity
	var err error
	if lock {
		o, err = s.Opportunities.ByIDForUpdate(ctx, oppID)
	} else {
		o, err = s.Opportunities.ByID(ctx, oppID)
	}
	if err != nil {
		return nil, nil, err
	}
	ev, err := s.ownEvent(ctx, actor, o.EventID)
	if err != nil {
		return nil, nil, domain.ErrOpportunityNotFound
	}
	return o, ev, nil
}

// ======================= EVENTOS =======================

type EventInput struct {
	EstablishmentID   uuid.UUID
	Name, Description string
	StartsAt, EndsAt  time.Time
}

func (s *Service) CreateEvent(ctx context.Context, actor shared.Actor, in EventInput) (*domain.Event, error) {
	est, err := s.Establishments.ByID(ctx, in.EstablishmentID)
	if err != nil || (!actor.IsAdmin() && est.ContractorID != actor.UserID) {
		return nil, catalog.ErrEstablishmentNotFound
	}
	ev := &domain.Event{ID: uuid.New(), EstablishmentID: est.ID, Name: strings.TrimSpace(in.Name),
		Description: text.Ptr(in.Description), StartsAt: in.StartsAt.UTC(), EndsAt: in.EndsAt.UTC(), Status: domain.EventScheduled}
	if l := len([]rune(ev.Name)); l < 2 || l > 160 {
		return nil, invalid("name", "de 2 a 160 caracteres")
	}
	if !ev.StartsAt.After(s.Now()) {
		return nil, invalid("starts_at", "o evento precisa começar no futuro")
	}
	if err := domain.ValidateEvent(ev); err != nil {
		return nil, err
	}
	return ev, s.Events.Create(ctx, ev)
}

func (s *Service) UpdateEvent(ctx context.Context, actor shared.Actor, id uuid.UUID, in EventInput) (*domain.Event, error) {
	var out *domain.Event
	err := s.Tx.WithinTx(ctx, func(ctx context.Context) error {
		ev, err := s.ownEvent(ctx, actor, id)
		if err != nil {
			return err
		}
		if ev.Status != domain.EventScheduled {
			return domain.ErrInvalidStatus
		}
		timesChanged := !ev.StartsAt.Equal(in.StartsAt) || !ev.EndsAt.Equal(in.EndsAt)
		if timesChanged {
			workers, err := s.Workers.ByEvent(ctx, id)
			if err != nil {
				return err
			}
			for _, w := range workers {
				if w.Status == domain.WorkerConfirmed {
					return shared.NewBusinessRule("HAS_CONFIRMED_WORKERS",
						"Há profissionais confirmados: o horário do evento não pode mudar. Cancele e crie outro se necessário.")
				}
			}
		}
		ev.Name, ev.Description, ev.StartsAt, ev.EndsAt = strings.TrimSpace(in.Name), text.Ptr(in.Description), in.StartsAt.UTC(), in.EndsAt.UTC()
		if err := domain.ValidateEvent(ev); err != nil {
			return err
		}
		out = ev
		return s.Events.Update(ctx, ev)
	})
	return out, err
}

type EventDetail struct {
	Event         domain.Event
	Opportunities []domain.OpportunityView
}

func (s *Service) GetEvent(ctx context.Context, actor shared.Actor, id uuid.UUID) (*EventDetail, error) {
	ev, err := s.ownEvent(ctx, actor, id)
	if err != nil {
		return nil, err
	}
	opps, err := s.Opportunities.ByEvent(ctx, id)
	if err != nil {
		return nil, err
	}
	views := make([]domain.OpportunityView, 0, len(opps))
	for _, o := range opps {
		v, err := s.Opportunities.View(ctx, o.ID)
		if err != nil {
			return nil, err
		}
		views = append(views, *v)
	}
	return &EventDetail{Event: *ev, Opportunities: views}, nil
}

func (s *Service) ListEvents(ctx context.Context, actor shared.Actor, establishmentID *uuid.UUID, when string, page shared.Page) ([]domain.EventSummary, int64, error) {
	var owner *uuid.UUID
	if !actor.IsAdmin() {
		owner = &actor.UserID
	}
	if when != domain.WhenAll && when != domain.WhenUpcoming && when != domain.WhenPast {
		return nil, 0, invalid("when", "use upcoming ou past")
	}
	return s.Events.List(ctx, owner, establishmentID, when, s.Now(), page)
}

// CancelEvent cancela o evento e, em cascata, vagas, candidaturas pendentes e escalas.
// Nada é apagado: status e motivo ficam registrados, e a auditoria guarda quem fez.
func (s *Service) CancelEvent(ctx context.Context, actor shared.Actor, id uuid.UUID, reason string) error {
	reason = strings.TrimSpace(reason)
	if len([]rune(reason)) < 5 {
		return domain.ErrReasonRequired
	}
	out := &appnotify.Outbox{}
	err := s.Tx.WithinTx(ctx, func(ctx context.Context) error {
		ev, err := s.ownEvent(ctx, actor, id)
		if err != nil {
			return err
		}
		if ev.Status != domain.EventScheduled && ev.Status != domain.EventInProgress {
			return domain.ErrInvalidStatus
		}
		ev.Status, ev.CancelReason = domain.EventCancelled, &reason
		if err := s.Events.Update(ctx, ev); err != nil {
			return err
		}
		opps, err := s.Opportunities.ByEvent(ctx, id)
		if err != nil {
			return err
		}
		for i := range opps {
			if err := s.cancelOpportunityTx(ctx, &opps[i], ev, reason, out); err != nil {
				return err
			}
		}
		return s.Audit.Record(ctx, actor.UserID, "event_cancelled", "event", ev.ID, map[string]any{"reason": reason})
	})
	if err == nil {
		out.Flush(ctx)
	}
	return err
}

func (s *Service) cancelOpportunityTx(ctx context.Context, o *domain.Opportunity, ev *domain.Event, reason string, out *appnotify.Outbox) error {
	if o.Status == domain.OppCancelled || o.Status == domain.OppCompleted {
		return nil
	}
	pending, err := s.Applications.ByOpportunity(ctx, o.ID, domain.AppPending)
	if err != nil {
		return err
	}
	for _, a := range pending {
		out.Add(s.Notifier, a.FreelancerID, "opportunity_cancelled", "Vaga cancelada: "+o.Title,
			"A vaga em “"+ev.Name+"” foi cancelada pelo contratante. Motivo: "+reason, "/candidaturas")
	}
	if err := s.Applications.CancelPendingByOpportunity(ctx, o.ID); err != nil {
		return err
	}
	workers, err := s.Workers.ByEvent(ctx, ev.ID)
	if err != nil {
		return err
	}
	for i := range workers {
		w := &workers[i]
		if w.OpportunityID != o.ID || w.Status != domain.WorkerConfirmed {
			continue
		}
		w.Status, w.CancelReason = domain.WorkerCancelled, &reason
		if err := s.Workers.Update(ctx, w); err != nil {
			return err
		}
		out.Add(s.Notifier, w.FreelancerID, "work_cancelled", "Trabalho cancelado: "+o.Title,
			fmt.Sprintf("O trabalho de %s em “%s” foi cancelado. Motivo: %s", fmtWhen(w.StartsAt, s.Location), ev.Name, reason),
			"/agenda")
	}
	o.Status, o.CancelReason = domain.OppCancelled, &reason
	return s.Opportunities.Update(ctx, o)
}

func (s *Service) StartEvent(ctx context.Context, actor shared.Actor, id uuid.UUID) (*domain.Event, error) {
	var out *domain.Event
	err := s.Tx.WithinTx(ctx, func(ctx context.Context) error {
		ev, err := s.ownEvent(ctx, actor, id)
		if err != nil {
			return err
		}
		if ev.Status != domain.EventScheduled {
			return domain.ErrInvalidStatus
		}
		if s.Now().Before(ev.StartsAt.Add(-domain.CheckInOpensBefore)) {
			return shared.NewBusinessRule("TOO_EARLY", "O evento só pode ser iniciado a partir de 1 hora antes do horário.")
		}
		ev.Status = domain.EventInProgress
		opps, err := s.Opportunities.ByEvent(ctx, id)
		if err != nil {
			return err
		}
		for i := range opps {
			if opps[i].Status == domain.OppOpen || opps[i].Status == domain.OppUnderReview || opps[i].Status == domain.OppFilled {
				opps[i].Status = domain.OppInProgress
				if err := s.Opportunities.Update(ctx, &opps[i]); err != nil {
					return err
				}
			}
		}
		if err := s.Applications.CancelPendingByEventStart(ctx, id); err != nil {
			return err
		}
		out = ev
		return s.Events.Update(ctx, ev)
	})
	return out, err
}

// CompleteEvent fecha o evento: quem teve presença confirmada conclui o trabalho (e pode
// avaliar e receber); quem não compareceu fica como "não compareceu".
func (s *Service) CompleteEvent(ctx context.Context, actor shared.Actor, id uuid.UUID) (*domain.Event, error) {
	out := &appnotify.Outbox{}
	var ev *domain.Event
	err := s.Tx.WithinTx(ctx, func(ctx context.Context) error {
		var err error
		if ev, err = s.ownEvent(ctx, actor, id); err != nil {
			return err
		}
		if ev.Status != domain.EventInProgress && ev.Status != domain.EventScheduled {
			return domain.ErrInvalidStatus
		}
		if s.Now().Before(ev.StartsAt) {
			return shared.NewBusinessRule("NOT_STARTED", "O evento ainda não começou.")
		}
		workers, err := s.Workers.ByEvent(ctx, id)
		if err != nil {
			return err
		}
		for i := range workers {
			w := &workers[i]
			if w.Status != domain.WorkerConfirmed {
				continue
			}
			att, err := s.Attendance.ByWorker(ctx, w.ID)
			if err != nil {
				att = nil
			}
			w.Status = domain.FinalWorkerStatus(att)
			if err := s.Workers.Update(ctx, w); err != nil {
				return err
			}
			if w.Status == domain.WorkerCompleted {
				out.Add(s.Notifier, w.FreelancerID, "work_completed", "Trabalho concluído: "+ev.Name,
					"Obrigado pelo trabalho! Avalie o contratante para ajudar outros profissionais.", "/historico")
			}
		}
		opps, err := s.Opportunities.ByEvent(ctx, id)
		if err != nil {
			return err
		}
		for i := range opps {
			if opps[i].Status != domain.OppCancelled {
				opps[i].Status = domain.OppCompleted
				if err := s.Opportunities.Update(ctx, &opps[i]); err != nil {
					return err
				}
			}
		}
		if err := s.Applications.CancelPendingByEventStart(ctx, id); err != nil {
			return err
		}
		ev.Status = domain.EventCompleted
		if err := s.Events.Update(ctx, ev); err != nil {
			return err
		}
		return s.Audit.Record(ctx, actor.UserID, "event_completed", "event", ev.ID, nil)
	})
	if err == nil {
		out.Flush(ctx)
	}
	return ev, err
}

// ======================= VAGAS =======================

type OpportunityInput struct {
	EventID                                      uuid.UUID
	CategoryID                                   uuid.UUID
	Title, Description, Requirements, Additional string
	Slots                                        int
	PayAmountCents                               int64
	PayType                                      string
	StartsAt, EndsAt, ApplicationDeadline        *time.Time
}

func (in OpportunityInput) apply(o *domain.Opportunity, ev *domain.Event) {
	o.CategoryID, o.Title, o.Description = in.CategoryID, strings.TrimSpace(in.Title), strings.TrimSpace(in.Description)
	o.Requirements, o.AdditionalInfo = text.Ptr(in.Requirements), text.Ptr(in.Additional)
	o.Slots, o.PayAmountCents, o.PayType = in.Slots, in.PayAmountCents, in.PayType
	o.StartsAt, o.EndsAt = ev.StartsAt, ev.EndsAt
	if in.StartsAt != nil {
		o.StartsAt = in.StartsAt.UTC()
	}
	if in.EndsAt != nil {
		o.EndsAt = in.EndsAt.UTC()
	}
	o.ApplicationDeadline = o.StartsAt.Add(-2 * time.Hour)
	if in.ApplicationDeadline != nil {
		o.ApplicationDeadline = in.ApplicationDeadline.UTC()
	}
}

func (s *Service) validateOpportunity(ctx context.Context, o *domain.Opportunity, ev *domain.Event) error {
	if l := len([]rune(o.Title)); l < 3 || l > 160 {
		return invalid("title", "de 3 a 160 caracteres")
	}
	if o.Description == "" {
		return invalid("description", "descreva o serviço")
	}
	if err := domain.ValidateOpportunity(o, ev); err != nil {
		return err
	}
	if !o.ApplicationDeadline.After(s.Now()) {
		return invalid("application_deadline", "o prazo de candidatura precisa estar no futuro")
	}
	c, err := s.Categories.ByID(ctx, o.CategoryID)
	if err != nil {
		return invalid("category_id", "função inexistente")
	}
	if !c.IsActive {
		return invalid("category_id", "função desativada")
	}
	return nil
}

func (s *Service) CreateOpportunity(ctx context.Context, actor shared.Actor, in OpportunityInput) (*domain.OpportunityView, error) {
	var id uuid.UUID
	err := s.Tx.WithinTx(ctx, func(ctx context.Context) error {
		ev, err := s.ownEvent(ctx, actor, in.EventID)
		if err != nil {
			return err
		}
		if ev.Status != domain.EventScheduled {
			return shared.NewBusinessRule("EVENT_NOT_SCHEDULED", "Só é possível abrir vagas em eventos agendados.")
		}
		o := &domain.Opportunity{ID: uuid.New(), EventID: ev.ID, Status: domain.OppOpen}
		in.apply(o, ev)
		if err := s.validateOpportunity(ctx, o, ev); err != nil {
			return err
		}
		id = o.ID
		return s.Opportunities.Create(ctx, o)
	})
	if err != nil {
		return nil, err
	}
	return s.Opportunities.View(ctx, id)
}

func (s *Service) UpdateOpportunity(ctx context.Context, actor shared.Actor, id uuid.UUID, in OpportunityInput) (*domain.OpportunityView, error) {
	err := s.Tx.WithinTx(ctx, func(ctx context.Context) error {
		o, ev, err := s.ownOpportunity(ctx, actor, id, true)
		if err != nil {
			return err
		}
		if o.Status != domain.OppOpen && o.Status != domain.OppUnderReview && o.Status != domain.OppFilled {
			return domain.ErrInvalidStatus
		}
		filled, err := s.Workers.CountActive(ctx, id)
		if err != nil {
			return err
		}
		before := *o
		in.apply(o, ev)
		if filled > 0 && (!o.StartsAt.Equal(before.StartsAt) || !o.EndsAt.Equal(before.EndsAt) || o.PayAmountCents != before.PayAmountCents ||
			o.PayType != before.PayType) {
			return shared.NewBusinessRule("HAS_CONFIRMED_WORKERS",
				"Há profissionais confirmados: horário e remuneração não podem mudar.")
		}
		if o.Slots < filled {
			return invalid("slots", fmt.Sprintf("já há %d profissionais confirmados", filled))
		}
		if err := s.validateOpportunity(ctx, o, ev); err != nil {
			return err
		}
		o.Status = domain.StatusAfterHeadcount(o, filled, s.Now())
		return s.Opportunities.Update(ctx, o)
	})
	if err != nil {
		return nil, err
	}
	return s.Opportunities.View(ctx, id)
}

func (s *Service) CancelOpportunity(ctx context.Context, actor shared.Actor, id uuid.UUID, reason string) error {
	reason = strings.TrimSpace(reason)
	if len([]rune(reason)) < 5 {
		return domain.ErrReasonRequired
	}
	out := &appnotify.Outbox{}
	err := s.Tx.WithinTx(ctx, func(ctx context.Context) error {
		o, ev, err := s.ownOpportunity(ctx, actor, id, true)
		if err != nil {
			return err
		}
		if o.Status == domain.OppCancelled || o.Status == domain.OppCompleted {
			return domain.ErrInvalidStatus
		}
		if err := s.cancelOpportunityTx(ctx, o, ev, reason, out); err != nil {
			return err
		}
		return s.Audit.Record(ctx, actor.UserID, "opportunity_cancelled", "opportunity", o.ID, map[string]any{"reason": reason})
	})
	if err == nil {
		out.Flush(ctx)
	}
	return err
}

type SearchInput struct {
	domain.OpportunitySearch
	FitsMyAvailability bool
}

// Search lista vagas abertas para freelancers (ou todas as do contratante, com filtros).
func (s *Service) Search(ctx context.Context, actor shared.Actor, in SearchInput) ([]domain.OpportunityView, int64, error) {
	q := in.OpportunitySearch
	q.OnlyOpen = actor.Role == "freelancer"
	if actor.Role == "contractor" {
		// Contratante só lista vagas dos próprios estabelecimentos.
		if q.EstablishmentID == nil {
			return nil, 0, invalid("establishment_id", "informe o estabelecimento")
		}
		est, err := s.Establishments.ByID(ctx, *q.EstablishmentID)
		if err != nil || est.ContractorID != actor.UserID {
			return nil, 0, catalog.ErrEstablishmentNotFound
		}
	}
	if !in.FitsMyAvailability || actor.Role != "freelancer" {
		return s.Opportunities.Search(ctx, q)
	}
	// Filtro de disponibilidade: compara o turno com as janelas semanais do freelancer.
	avail, err := s.Freelancers.Availability(ctx, actor.UserID)
	if err != nil {
		return nil, 0, err
	}
	page := q.Page.Normalize()
	q.Page = shared.Page{Limit: 100}
	var matched []domain.OpportunityView
	for offset := 0; offset < 1000; offset += 100 {
		q.Page.Offset = offset
		items, total, err := s.Opportunities.Search(ctx, q)
		if err != nil {
			return nil, 0, err
		}
		for _, it := range items {
			if catalog.Covers(avail, it.StartsAt, it.EndsAt, s.Location) {
				matched = append(matched, it)
			}
		}
		if int64(offset+100) >= total {
			break
		}
	}
	total := int64(len(matched))
	if page.Offset >= len(matched) {
		return []domain.OpportunityView{}, total, nil
	}
	end := min(page.Offset+page.Limit, len(matched))
	return matched[page.Offset:end], total, nil
}

type OpportunityDetail struct {
	View          domain.OpportunityView
	MyApplication *domain.Application
	EstimatedPay  int64
}

func (s *Service) GetOpportunity(ctx context.Context, actor shared.Actor, id uuid.UUID) (*OpportunityDetail, error) {
	v, err := s.Opportunities.View(ctx, id)
	if err != nil {
		return nil, err
	}
	switch actor.Role {
	case "contractor":
		if v.ContractorID != actor.UserID {
			return nil, domain.ErrOpportunityNotFound
		}
	case "freelancer":
		if v.Status != domain.OppOpen {
			// Freelancer só vê vaga fechada se tiver se candidatado a ela.
			if apps, _, _ := s.Applications.ByFreelancer(ctx, actor.UserID, shared.Page{Limit: 100}); !hasApp(apps, id) {
				return nil, domain.ErrOpportunityNotFound
			}
		}
	}
	d := &OpportunityDetail{View: *v, EstimatedPay: domain.EstimatedPayCents(v.PayType, v.PayAmountCents, v.StartsAt, v.EndsAt)}
	if actor.Role == "freelancer" {
		apps, _, err := s.Applications.ByFreelancer(ctx, actor.UserID, shared.Page{Limit: 100})
		if err != nil {
			return nil, err
		}
		for i := range apps {
			if apps[i].OpportunityID == id {
				d.MyApplication = &apps[i].Application
			}
		}
	}
	return d, nil
}

func hasApp(apps []domain.ApplicationView, oppID uuid.UUID) bool {
	for _, a := range apps {
		if a.OpportunityID == oppID {
			return true
		}
	}
	return false
}

// ======================= CANDIDATURAS =======================

func (s *Service) Apply(ctx context.Context, actor shared.Actor, oppID uuid.UUID, message string) (*domain.Application, error) {
	if len([]rune(message)) > 1000 {
		return nil, invalid("message", "no máximo 1000 caracteres")
	}
	var app *domain.Application
	var contractor uuid.UUID
	var title string
	err := s.Tx.WithinTx(ctx, func(ctx context.Context) error {
		o, err := s.Opportunities.ByID(ctx, oppID)
		if err != nil {
			return err
		}
		if err := domain.CanApply(o, s.Now()); err != nil {
			return err
		}
		// Regra: não aceitar candidatura que conflita com trabalho já confirmado.
		conflicts, err := s.Workers.Overlapping(ctx, actor.UserID, o.StartsAt, o.EndsAt)
		if err != nil {
			return err
		}
		if len(conflicts) > 0 {
			return shared.NewConflict("SCHEDULE_CONFLICT", "Você já tem um trabalho confirmado nesse horário.")
		}
		if contractor, err = s.Events.ContractorOf(ctx, o.EventID); err != nil {
			return err
		}
		title = o.Title
		app = &domain.Application{ID: uuid.New(), OpportunityID: o.ID, FreelancerID: actor.UserID,
			Status: domain.AppPending, Message: text.Ptr(message)}
		return s.Applications.Create(ctx, app) // UNIQUE impede candidatura duplicada
	})
	if err != nil {
		return nil, err
	}
	s.Notifier.Notify(ctx, contractor, "application_received", "Nova candidatura: "+title,
		"Um profissional se candidatou à sua vaga.", "/vagas/"+oppID.String()+"/candidatos")
	return app, nil
}

func (s *Service) Withdraw(ctx context.Context, actor shared.Actor, appID uuid.UUID) error {
	return s.Tx.WithinTx(ctx, func(ctx context.Context) error {
		a, err := s.Applications.ByID(ctx, appID)
		if err != nil || a.FreelancerID != actor.UserID {
			return domain.ErrApplicationNotFound
		}
		if a.Status != domain.AppPending {
			return shared.NewBusinessRule("NOT_PENDING", "Só candidaturas pendentes podem ser retiradas. Se já foi aprovado, cancele a participação na agenda.")
		}
		a.Status = domain.AppWithdrawn
		return s.Applications.Update(ctx, a)
	})
}

func (s *Service) MyApplications(ctx context.Context, actor shared.Actor, page shared.Page) ([]domain.ApplicationView, int64, error) {
	return s.Applications.ByFreelancer(ctx, actor.UserID, page)
}

func (s *Service) OpportunityApplications(ctx context.Context, actor shared.Actor, oppID uuid.UUID, status string) ([]domain.ApplicationView, error) {
	if _, _, err := s.ownOpportunity(ctx, actor, oppID, false); err != nil {
		return nil, err
	}
	return s.Applications.ByOpportunity(ctx, oppID, status)
}

// Approve é a operação crítica: trava a vaga, confere ocupação e conflito de horário,
// cria a escala e a presença, e recalcula o status da vaga — tudo na mesma transação.
func (s *Service) Approve(ctx context.Context, actor shared.Actor, appID uuid.UUID, note string) (*domain.Worker, error) {
	var w *domain.Worker
	var o *domain.Opportunity
	var ev *domain.Event
	err := s.Tx.WithinTx(ctx, func(ctx context.Context) error {
		a, err := s.Applications.ByID(ctx, appID)
		if err != nil {
			return err
		}
		if o, ev, err = s.ownOpportunity(ctx, actor, a.OpportunityID, true); err != nil {
			return domain.ErrApplicationNotFound
		}
		if a.Status != domain.AppPending {
			return shared.NewBusinessRule("NOT_PENDING", "Esta candidatura já foi decidida.")
		}
		if o.Status == domain.OppFilled {
			return domain.ErrNoSlots
		}
		now := s.Now()
		if err := domain.CanDecide(o, now); err != nil {
			return err
		}
		filled, err := s.Workers.CountActive(ctx, o.ID)
		if err != nil {
			return err
		}
		if filled >= o.Slots {
			return domain.ErrNoSlots
		}
		conflicts, err := s.Workers.Overlapping(ctx, a.FreelancerID, o.StartsAt, o.EndsAt)
		if err != nil {
			return err
		}
		if len(conflicts) > 0 {
			return domain.ErrScheduleConflict
		}
		w = &domain.Worker{ID: uuid.New(), ApplicationID: a.ID, OpportunityID: o.ID, EventID: o.EventID,
			FreelancerID: a.FreelancerID, StartsAt: o.StartsAt, EndsAt: o.EndsAt, Status: domain.WorkerConfirmed}
		// A exclusion constraint do banco é a garantia final contra corrida entre duas vagas.
		if err := s.Workers.Create(ctx, w); err != nil {
			return err
		}
		if err := s.Attendance.Create(ctx, &domain.Attendance{ID: uuid.New(), EventWorkerID: w.ID,
			Status: domain.AttPending, Method: "manual"}); err != nil {
			return err
		}
		a.Status, a.DecidedAt, a.DecidedBy, a.DecisionNote = domain.AppApproved, &now, &actor.UserID, text.Ptr(note)
		if err := s.Applications.Update(ctx, a); err != nil {
			return err
		}
		o.Status = domain.StatusAfterHeadcount(o, filled+1, now)
		if err := s.Opportunities.Update(ctx, o); err != nil {
			return err
		}
		return s.Audit.Record(ctx, actor.UserID, "application_approved", "application", a.ID, map[string]any{"worker_id": w.ID})
	})
	if err != nil {
		return nil, err
	}
	s.Notifier.Notify(ctx, w.FreelancerID, "application_approved", "Você foi aprovado(a): "+o.Title,
		fmt.Sprintf("Seu trabalho em “%s” está confirmado para %s. Já está na sua agenda.", ev.Name, fmtWhen(o.StartsAt, s.Location)),
		"/agenda")
	return w, nil
}

func (s *Service) Reject(ctx context.Context, actor shared.Actor, appID uuid.UUID, note string) error {
	var a *domain.Application
	var title string
	err := s.Tx.WithinTx(ctx, func(ctx context.Context) error {
		var err error
		if a, err = s.Applications.ByID(ctx, appID); err != nil {
			return err
		}
		o, _, err := s.ownOpportunity(ctx, actor, a.OpportunityID, false)
		if err != nil {
			return domain.ErrApplicationNotFound
		}
		if a.Status != domain.AppPending {
			return shared.NewBusinessRule("NOT_PENDING", "Esta candidatura já foi decidida.")
		}
		now := s.Now()
		title = o.Title
		a.Status, a.DecidedAt, a.DecidedBy, a.DecisionNote = domain.AppRejected, &now, &actor.UserID, text.Ptr(note)
		if err := s.Applications.Update(ctx, a); err != nil {
			return err
		}
		return s.Audit.Record(ctx, actor.UserID, "application_rejected", "application", a.ID, nil)
	})
	if err == nil {
		s.Notifier.Notify(ctx, a.FreelancerID, "application_rejected", "Candidatura não aprovada: "+title,
			"Obrigado pelo interesse. Continue acompanhando as novas oportunidades.", "/candidaturas")
	}
	return err
}

// ======================= ESCALA E PRESENÇA =======================

// CancelWorker: o contratante pode retirar alguém da escala a qualquer momento antes da
// conclusão; o freelancer pode desistir até 12h antes. Sempre com motivo e auditoria.
func (s *Service) CancelWorker(ctx context.Context, actor shared.Actor, workerID uuid.UUID, reason string) error {
	reason = strings.TrimSpace(reason)
	if len([]rune(reason)) < 5 {
		return domain.ErrReasonRequired
	}
	var notifyUser uuid.UUID
	var msg string
	err := s.Tx.WithinTx(ctx, func(ctx context.Context) error {
		w, err := s.Workers.ByID(ctx, workerID)
		if err != nil {
			return err
		}
		if w.Status != domain.WorkerConfirmed {
			return domain.ErrInvalidStatus
		}
		owner, err := s.Events.ContractorOf(ctx, w.EventID)
		if err != nil {
			return err
		}
		switch {
		case actor.UserID == w.FreelancerID:
			if w.StartsAt.Sub(s.Now()) < domain.FreelancerCancelNotice {
				return domain.ErrCancelTooLate
			}
			notifyUser, msg = owner, "Um profissional desistiu da escala. Motivo: "+reason
		case actor.UserID == owner || actor.IsAdmin():
			notifyUser, msg = w.FreelancerID, "Você foi retirado(a) da escala. Motivo: "+reason
		default:
			return domain.ErrWorkerNotFound
		}
		o, err := s.Opportunities.ByIDForUpdate(ctx, w.OpportunityID)
		if err != nil {
			return err
		}
		w.Status, w.CancelReason = domain.WorkerCancelled, &reason
		if err := s.Workers.Update(ctx, w); err != nil {
			return err
		}
		a, err := s.Applications.ByID(ctx, w.ApplicationID)
		if err != nil {
			return err
		}
		a.Status = domain.AppCancelled
		if err := s.Applications.Update(ctx, a); err != nil {
			return err
		}
		filled, err := s.Workers.CountActive(ctx, o.ID)
		if err != nil {
			return err
		}
		o.Status = domain.StatusAfterHeadcount(o, filled, s.Now()) // a vaga liberada reabre
		if err := s.Opportunities.Update(ctx, o); err != nil {
			return err
		}
		return s.Audit.Record(ctx, actor.UserID, "worker_cancelled", "event_worker", w.ID, map[string]any{"reason": reason})
	})
	if err == nil {
		s.Notifier.Notify(ctx, notifyUser, "work_cancelled", "Escala alterada", msg, "/agenda")
	}
	return err
}

func (s *Service) MySchedule(ctx context.Context, actor shared.Actor, from, to time.Time) ([]domain.ScheduleItem, error) {
	if to.Sub(from) > 400*24*time.Hour || !to.After(from) {
		return nil, invalid("to", "intervalo inválido (máximo de 400 dias)")
	}
	return s.Workers.Schedule(ctx, domain.ScheduleFilter{FreelancerID: &actor.UserID, From: from, To: to})
}

func (s *Service) ContractorSchedule(ctx context.Context, actor shared.Actor, from, to time.Time, establishmentID *uuid.UUID) ([]domain.ScheduleItem, error) {
	if to.Sub(from) > 400*24*time.Hour || !to.After(from) {
		return nil, invalid("to", "intervalo inválido (máximo de 400 dias)")
	}
	f := domain.ScheduleFilter{EstablishmentID: establishmentID, From: from, To: to}
	if !actor.IsAdmin() {
		f.ContractorID = &actor.UserID
	}
	return s.Workers.Schedule(ctx, f)
}

func (s *Service) Roster(ctx context.Context, actor shared.Actor, eventID uuid.UUID) ([]domain.ScheduleItem, error) {
	ev, err := s.ownEvent(ctx, actor, eventID)
	if err != nil {
		return nil, err
	}
	return s.Workers.Schedule(ctx, domain.ScheduleFilter{EventID: &ev.ID, From: ev.StartsAt.Add(-24 * time.Hour),
		To: ev.EndsAt.Add(24 * time.Hour), IncludeCancelled: true})
}

type CheckInput struct {
	Latitude, Longitude *float64
}

func (s *Service) CheckIn(ctx context.Context, actor shared.Actor, workerID uuid.UUID, in CheckInput) (*domain.Attendance, error) {
	var att *domain.Attendance
	err := s.Tx.WithinTx(ctx, func(ctx context.Context) error {
		w, err := s.Workers.ByID(ctx, workerID)
		if err != nil || w.FreelancerID != actor.UserID {
			return domain.ErrWorkerNotFound
		}
		now := s.Now()
		if err := domain.CheckInAllowed(w, now); err != nil {
			return err
		}
		if att, err = s.Attendance.ByWorker(ctx, w.ID); err != nil {
			return err
		}
		if att.CheckInAt != nil {
			return shared.NewConflict("ALREADY_CHECKED_IN", "Check-in já registrado.")
		}
		att.CheckInAt, att.LateMinutes = &now, domain.LateMinutes(w.StartsAt, now)
		att.Status = domain.AttPresent
		if att.LateMinutes > 0 {
			att.Status = domain.AttLate
		}
		if in.Latitude != nil && in.Longitude != nil {
			att.Method, att.Latitude, att.Longitude = "geolocation", in.Latitude, in.Longitude
		}
		return s.Attendance.Update(ctx, att)
	})
	return att, err
}

func (s *Service) CheckOut(ctx context.Context, actor shared.Actor, workerID uuid.UUID) (*domain.Attendance, error) {
	var att *domain.Attendance
	err := s.Tx.WithinTx(ctx, func(ctx context.Context) error {
		w, err := s.Workers.ByID(ctx, workerID)
		if err != nil || w.FreelancerID != actor.UserID {
			return domain.ErrWorkerNotFound
		}
		if att, err = s.Attendance.ByWorker(ctx, w.ID); err != nil {
			return err
		}
		if att.CheckInAt == nil {
			return shared.NewBusinessRule("NO_CHECK_IN", "Faça o check-in antes do check-out.")
		}
		if att.CheckOutAt != nil {
			return shared.NewConflict("ALREADY_CHECKED_OUT", "Check-out já registrado.")
		}
		now := s.Now()
		att.CheckOutAt = &now
		return s.Attendance.Update(ctx, att)
	})
	return att, err
}

type ConfirmInput struct {
	Status                string
	CheckInAt, CheckOutAt *time.Time
	Notes                 string
}

// ConfirmAttendance: o contratante confirma ou corrige a presença (a palavra final é dele).
func (s *Service) ConfirmAttendance(ctx context.Context, actor shared.Actor, workerID uuid.UUID, in ConfirmInput) (*domain.Attendance, error) {
	switch in.Status {
	case domain.AttPresent, domain.AttLate, domain.AttAbsent:
	default:
		return nil, invalid("status", "use present, late ou absent")
	}
	var att *domain.Attendance
	err := s.Tx.WithinTx(ctx, func(ctx context.Context) error {
		w, err := s.Workers.ByID(ctx, workerID)
		if err != nil {
			return err
		}
		if _, err := s.ownEvent(ctx, actor, w.EventID); err != nil {
			return domain.ErrWorkerNotFound
		}
		if w.Status != domain.WorkerConfirmed {
			return domain.ErrInvalidStatus
		}
		now := s.Now()
		if now.Before(w.StartsAt) {
			return shared.NewBusinessRule("NOT_STARTED", "A presença só pode ser confirmada depois do início do turno.")
		}
		if att, err = s.Attendance.ByWorker(ctx, w.ID); err != nil {
			return err
		}
		if in.CheckInAt != nil {
			att.CheckInAt = in.CheckInAt
		}
		if in.CheckOutAt != nil {
			att.CheckOutAt = in.CheckOutAt
		}
		if in.Status == domain.AttAbsent {
			att.CheckInAt, att.CheckOutAt, att.LateMinutes = nil, nil, 0
		} else {
			if att.CheckInAt == nil {
				att.CheckInAt = &w.StartsAt
			}
			att.LateMinutes = domain.LateMinutes(w.StartsAt, *att.CheckInAt)
		}
		if att.CheckOutAt != nil && att.CheckInAt != nil && !att.CheckOutAt.After(*att.CheckInAt) {
			return invalid("check_out_at", "a saída deve ser depois da entrada")
		}
		att.Status, att.ConfirmedBy, att.ConfirmedAt, att.Notes = in.Status, &actor.UserID, &now, text.Ptr(in.Notes)
		if err := s.Attendance.Update(ctx, att); err != nil {
			return err
		}
		return s.Audit.Record(ctx, actor.UserID, "attendance_confirmed", "event_worker", w.ID, map[string]any{"status": in.Status})
	})
	return att, err
}
