// Package staffing é o núcleo do negócio: eventos, oportunidades (vagas), candidaturas,
// escala (event_workers) e presença.
package staffing

import (
	"context"
	"math"
	"time"

	"github.com/google/uuid"

	"github.com/will-ferr/Freela-Eventos/backend/internal/domain/shared"
)

// ---------- status ----------

const (
	EventScheduled  = "scheduled"
	EventInProgress = "in_progress"
	EventCompleted  = "completed"
	EventCancelled  = "cancelled"

	OppOpen        = "open"
	OppUnderReview = "under_review"
	OppFilled      = "filled"
	OppInProgress  = "in_progress"
	OppCompleted   = "completed"
	OppCancelled   = "cancelled"

	AppPending   = "pending"
	AppApproved  = "approved"
	AppRejected  = "rejected"
	AppWithdrawn = "withdrawn"
	AppCancelled = "cancelled"

	WorkerConfirmed = "confirmed"
	WorkerCompleted = "completed"
	WorkerNoShow    = "no_show"
	WorkerCancelled = "cancelled"

	AttPending = "pending"
	AttPresent = "present"
	AttLate    = "late"
	AttAbsent  = "absent"

	PayHourly = "hourly"
	PayDaily  = "daily"
	PayFixed  = "fixed"
)

// LateToleranceMinutes: check-in até 10 min após o início não conta como atraso.
const LateToleranceMinutes = 10

// CheckInOpensBefore: o check-in abre 1 hora antes do turno.
const CheckInOpensBefore = time.Hour

// FreelancerCancelNotice: o freelancer pode desistir de um trabalho confirmado até 12h antes.
const FreelancerCancelNotice = 12 * time.Hour

// ---------- entidades ----------

type Event struct {
	ID              uuid.UUID
	EstablishmentID uuid.UUID
	Name            string
	Description     *string
	StartsAt        time.Time
	EndsAt          time.Time
	Status          string
	CancelReason    *string
	CreatedAt       time.Time
	UpdatedAt       time.Time
	DeletedAt       *time.Time
}

// EventSummary é o evento com o resumo da equipe (listagens do contratante).
type EventSummary struct {
	Event
	EstablishmentName   string
	Slots               int
	FilledSlots         int
	PendingApplications int
}

// Janela de tempo das listagens de eventos.
const (
	WhenAll      = ""
	WhenUpcoming = "upcoming" // ainda não terminou
	WhenPast     = "past"
)

type Opportunity struct {
	ID                  uuid.UUID
	EventID             uuid.UUID
	CategoryID          uuid.UUID
	Title               string
	Description         string
	Requirements        *string
	AdditionalInfo      *string
	Slots               int
	PayAmountCents      int64
	PayType             string
	StartsAt            time.Time
	EndsAt              time.Time
	ApplicationDeadline time.Time
	Status              string
	CancelReason        *string
	CreatedAt           time.Time
	UpdatedAt           time.Time
	DeletedAt           *time.Time
}

type Application struct {
	ID            uuid.UUID
	OpportunityID uuid.UUID
	FreelancerID  uuid.UUID
	Status        string
	Message       *string
	DecidedAt     *time.Time
	DecidedBy     *uuid.UUID
	DecisionNote  *string
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// Worker é uma pessoa confirmada na escala (tabela event_workers).
type Worker struct {
	ID            uuid.UUID
	ApplicationID uuid.UUID
	OpportunityID uuid.UUID
	EventID       uuid.UUID
	FreelancerID  uuid.UUID
	StartsAt      time.Time
	EndsAt        time.Time
	Status        string
	CancelReason  *string
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

type Attendance struct {
	ID            uuid.UUID
	EventWorkerID uuid.UUID
	CheckInAt     *time.Time
	CheckOutAt    *time.Time
	Status        string
	LateMinutes   int
	Method        string
	Latitude      *float64
	Longitude     *float64
	ConfirmedBy   *uuid.UUID
	ConfirmedAt   *time.Time
	Notes         *string
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// ---------- consultas ----------

type OpportunitySearch struct {
	State           string
	City            string
	CategoryID      *uuid.UUID
	From            *time.Time
	To              *time.Time
	MinPayCents     int64
	PayType         string
	EstablishmentID *uuid.UUID
	OnlyOpen        bool
	Page            shared.Page
}

// OpportunityView reúne a vaga e o contexto que a tela precisa (evento, local, vagas ocupadas).
type OpportunityView struct {
	Opportunity
	EventName         string
	EstablishmentID   uuid.UUID
	EstablishmentName string
	ContractorID      uuid.UUID
	City              string
	State             string
	Street            string
	Number            *string
	District          *string
	CategoryName      string
	FilledSlots       int
	ApplicationsCount int
}

type ScheduleItem struct {
	WorkerID          uuid.UUID
	WorkerStatus      string
	FreelancerID      uuid.UUID
	FreelancerName    string
	OpportunityID     uuid.UUID
	OpportunityTitle  string
	CategoryName      string
	EventID           uuid.UUID
	EventName         string
	EventStatus       string
	EstablishmentID   uuid.UUID
	EstablishmentName string
	City              string
	StartsAt          time.Time
	EndsAt            time.Time
	PayAmountCents    int64
	PayType           string
	AttendanceStatus  string
	CheckInAt         *time.Time
	CheckOutAt        *time.Time
	LateMinutes       int
}

type ScheduleFilter struct {
	FreelancerID     *uuid.UUID
	ContractorID     *uuid.UUID
	EstablishmentID  *uuid.UUID
	EventID          *uuid.UUID
	From             time.Time
	To               time.Time
	IncludeCancelled bool
}

type ApplicationView struct {
	Application
	FreelancerName    string
	FreelancerCity    *string
	FreelancerRating  float64
	FreelancerReviews int
	OpportunityTitle  string
	EventName         string
	StartsAt          time.Time
	EndsAt            time.Time
	OpportunityStatus string
}

// ---------- repositórios ----------

type EventRepository interface {
	Create(ctx context.Context, e *Event) error
	ByID(ctx context.Context, id uuid.UUID) (*Event, error)
	Update(ctx context.Context, e *Event) error
	ContractorOf(ctx context.Context, eventID uuid.UUID) (uuid.UUID, error)
	List(ctx context.Context, contractorID *uuid.UUID, establishmentID *uuid.UUID, when string, now time.Time, page shared.Page) ([]EventSummary, int64, error)
}

type OpportunityRepository interface {
	Create(ctx context.Context, o *Opportunity) error
	ByID(ctx context.Context, id uuid.UUID) (*Opportunity, error)
	ByIDForUpdate(ctx context.Context, id uuid.UUID) (*Opportunity, error)
	Update(ctx context.Context, o *Opportunity) error
	View(ctx context.Context, id uuid.UUID) (*OpportunityView, error)
	Search(ctx context.Context, s OpportunitySearch) ([]OpportunityView, int64, error)
	ByEvent(ctx context.Context, eventID uuid.UUID) ([]Opportunity, error)
}

type ApplicationRepository interface {
	Create(ctx context.Context, a *Application) error
	ByID(ctx context.Context, id uuid.UUID) (*Application, error)
	Update(ctx context.Context, a *Application) error
	ByFreelancer(ctx context.Context, freelancerID uuid.UUID, page shared.Page) ([]ApplicationView, int64, error)
	ByOpportunity(ctx context.Context, opportunityID uuid.UUID, status string) ([]ApplicationView, error)
	CancelPendingByOpportunity(ctx context.Context, opportunityID uuid.UUID) error
	// CancelPendingByEventStart encerra candidaturas pendentes quando o evento começa ou termina.
	CancelPendingByEventStart(ctx context.Context, eventID uuid.UUID) error
}

type WorkerRepository interface {
	Create(ctx context.Context, w *Worker) error
	ByID(ctx context.Context, id uuid.UUID) (*Worker, error)
	Update(ctx context.Context, w *Worker) error
	CountActive(ctx context.Context, opportunityID uuid.UUID) (int, error)
	Overlapping(ctx context.Context, freelancerID uuid.UUID, start, end time.Time) ([]Worker, error)
	ByEvent(ctx context.Context, eventID uuid.UUID) ([]Worker, error)
	Schedule(ctx context.Context, f ScheduleFilter) ([]ScheduleItem, error)
}

type AttendanceRepository interface {
	Create(ctx context.Context, a *Attendance) error
	ByWorker(ctx context.Context, workerID uuid.UUID) (*Attendance, error)
	Update(ctx context.Context, a *Attendance) error
}

// ---------- erros ----------

var (
	ErrEventNotFound       = shared.NewNotFound("EVENT_NOT_FOUND", "Evento não encontrado.")
	ErrOpportunityNotFound = shared.NewNotFound("OPPORTUNITY_NOT_FOUND", "Vaga não encontrada.")
	ErrApplicationNotFound = shared.NewNotFound("APPLICATION_NOT_FOUND", "Candidatura não encontrada.")
	ErrWorkerNotFound      = shared.NewNotFound("WORKER_NOT_FOUND", "Escala não encontrada.")

	ErrNotOpen          = shared.NewBusinessRule("OPPORTUNITY_NOT_OPEN", "Esta vaga não está aberta para candidaturas.")
	ErrDeadlinePassed   = shared.NewBusinessRule("DEADLINE_PASSED", "O prazo de candidatura desta vaga terminou.")
	ErrAlreadyApplied   = shared.NewConflict("ALREADY_APPLIED", "Você já se candidatou a esta vaga.")
	ErrNoSlots          = shared.NewBusinessRule("NO_SLOTS", "Todas as vagas desta oportunidade já foram preenchidas.")
	ErrScheduleConflict = shared.NewConflict("SCHEDULE_CONFLICT", "O freelancer já tem um trabalho confirmado nesse horário.")
	ErrInvalidStatus    = shared.NewBusinessRule("INVALID_STATUS", "Esta ação não é permitida no status atual.")
	ErrEventStarted     = shared.NewBusinessRule("EVENT_STARTED", "O evento já começou.")
	ErrShiftOutside     = shared.NewValidation("VALIDATION_ERROR", "Dados inválidos.",
		shared.FieldError{Field: "starts_at", Message: "o turno precisa estar dentro do horário do evento"})
	ErrCheckInWindow = shared.NewBusinessRule("CHECK_IN_WINDOW", "O check-in abre 1 hora antes do turno e fecha no fim dele.")
	ErrCancelTooLate = shared.NewBusinessRule("CANCEL_TOO_LATE",
		"Faltam menos de 12 horas para o turno. Fale diretamente com o contratante.")
	ErrReasonRequired = shared.NewValidation("VALIDATION_ERROR", "Dados inválidos.",
		shared.FieldError{Field: "reason", Message: "informe o motivo (fica registrado no histórico)"})
)

// ---------- regras ----------

// Overlaps: intervalos semiabertos [aS, aE) e [bS, bE). Um turno que termina às 23h não
// conflita com outro que começa às 23h.
func Overlaps(aS, aE, bS, bE time.Time) bool { return aS.Before(bE) && bS.Before(aE) }

// CanApply verifica as regras de candidatura independentes de banco.
func CanApply(o *Opportunity, now time.Time) error {
	if o.Status != OppOpen {
		return ErrNotOpen
	}
	if !now.Before(o.ApplicationDeadline) {
		return ErrDeadlinePassed
	}
	return nil
}

// CanDecide: candidaturas podem ser aprovadas enquanto a vaga está aberta ou em análise
// e o turno ainda não começou.
func CanDecide(o *Opportunity, now time.Time) error {
	if o.Status != OppOpen && o.Status != OppUnderReview {
		return ErrInvalidStatus
	}
	if !now.Before(o.StartsAt) {
		return ErrEventStarted
	}
	return nil
}

// StatusAfterHeadcount recalcula o status de uma vaga ativa conforme ocupação e prazo.
func StatusAfterHeadcount(o *Opportunity, filled int, now time.Time) string {
	switch o.Status {
	case OppOpen, OppUnderReview, OppFilled:
	default:
		return o.Status
	}
	if filled >= o.Slots {
		return OppFilled
	}
	if now.Before(o.ApplicationDeadline) {
		return OppOpen
	}
	return OppUnderReview
}

// ValidateShift: duração positiva, máximo 24h, prazo antes do início e dentro do evento.
func ValidateOpportunity(o *Opportunity, ev *Event) error {
	if o.Slots < 1 || o.Slots > 500 {
		return fieldErr("slots", "de 1 a 500 profissionais")
	}
	if o.PayAmountCents < 0 {
		return fieldErr("pay_amount_cents", "valor inválido")
	}
	switch o.PayType {
	case PayHourly, PayDaily, PayFixed:
	default:
		return fieldErr("pay_type", "use hourly, daily ou fixed")
	}
	if !o.EndsAt.After(o.StartsAt) || o.EndsAt.Sub(o.StartsAt) > 24*time.Hour {
		return fieldErr("ends_at", "o turno deve ter duração entre 1 minuto e 24 horas")
	}
	if o.ApplicationDeadline.After(o.StartsAt) {
		return fieldErr("application_deadline", "o prazo deve terminar antes do início do turno")
	}
	if o.StartsAt.Before(ev.StartsAt.Add(-12*time.Hour)) || o.EndsAt.After(ev.EndsAt.Add(12*time.Hour)) {
		// Montagem e desmontagem podem acontecer até 12h antes/depois do evento.
		return ErrShiftOutside
	}
	return nil
}

func ValidateEvent(e *Event) error {
	if !e.EndsAt.After(e.StartsAt) {
		return fieldErr("ends_at", "o término deve ser depois do início")
	}
	if e.EndsAt.Sub(e.StartsAt) > 72*time.Hour {
		return fieldErr("ends_at", "eventos podem durar no máximo 72 horas")
	}
	return nil
}

// EstimatedPayCents calcula quanto o turno vale: por hora (frações de 15 min),
// por diária (cada 24h iniciadas) ou valor fechado.
func EstimatedPayCents(payType string, amount int64, start, end time.Time) int64 {
	dur := end.Sub(start)
	switch payType {
	case PayHourly:
		quarters := math.Ceil(dur.Minutes() / 15)
		return int64(math.Round(float64(amount) * quarters / 4))
	case PayDaily:
		return amount * int64(math.Max(1, math.Ceil(dur.Hours()/24)))
	default:
		return amount
	}
}

// LateMinutes: minutos de atraso além da tolerância (0 se dentro dela).
func LateMinutes(shiftStart, checkIn time.Time) int {
	late := int(checkIn.Sub(shiftStart).Minutes())
	if late <= LateToleranceMinutes {
		return 0
	}
	return late
}

// CheckInAllowed: de 1h antes do início até o fim do turno.
func CheckInAllowed(w *Worker, now time.Time) error {
	if w.Status != WorkerConfirmed {
		return ErrInvalidStatus
	}
	if now.Before(w.StartsAt.Add(-CheckInOpensBefore)) || !now.Before(w.EndsAt) {
		return ErrCheckInWindow
	}
	return nil
}

// FinalWorkerStatus decide o resultado de cada pessoa ao concluir o evento.
func FinalWorkerStatus(att *Attendance) string {
	if att != nil && (att.Status == AttPresent || att.Status == AttLate) {
		return WorkerCompleted
	}
	return WorkerNoShow
}

func fieldErr(field, msg string) error {
	return shared.NewValidation("VALIDATION_ERROR", "Dados inválidos.", shared.FieldError{Field: field, Message: msg})
}
