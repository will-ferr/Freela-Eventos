// Package finance contém pagamentos e avaliações — ambos sempre vinculados a um trabalho.
package finance

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/will-ferr/Freela-Eventos/backend/internal/domain/shared"
)

const (
	PaymentPending   = "pending"
	PaymentPaid      = "paid"
	PaymentCancelled = "cancelled"
)

var PaymentMethods = map[string]string{"pix": "Pix", "cash": "Dinheiro", "bank_transfer": "Transferência", "other": "Outro"}

type Payment struct {
	ID            uuid.UUID
	EventWorkerID uuid.UUID
	AmountCents   int64
	Status        string
	Method        *string
	DueDate       *time.Time
	PaidAt        *time.Time
	Notes         *string
	CreatedBy     uuid.UUID
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

type PaymentView struct {
	Payment
	FreelancerID     uuid.UUID
	FreelancerName   string
	EventID          uuid.UUID
	EventName        string
	OpportunityTitle string
	WorkStartsAt     time.Time
}

type Review struct {
	ID            uuid.UUID
	EventWorkerID uuid.UUID
	ReviewerID    uuid.UUID
	RevieweeID    uuid.UUID
	Rating        int
	Comment       *string
	CreatedAt     time.Time
}

type ReviewView struct {
	Review
	ReviewerName string
	EventName    string
}

// PendingReview é um trabalho concluído que a pessoa ainda pode avaliar.
type PendingReview struct {
	WorkerID     uuid.UUID
	EventName    string
	RevieweeID   uuid.UUID
	RevieweeName string
	WorkEndedAt  time.Time
}

// WorkContext traz quem participou de um trabalho, para validar avaliações e pagamentos.
type WorkContext struct {
	WorkerID       uuid.UUID
	WorkerStatus   string
	FreelancerID   uuid.UUID
	ContractorID   uuid.UUID
	EventName      string
	PayAmountCents int64
	PayType        string
	StartsAt       time.Time
	EndsAt         time.Time
}

type PaymentFilter struct {
	FreelancerID *uuid.UUID
	ContractorID *uuid.UUID
	EventID      *uuid.UUID
	Status       string
	From         *time.Time
	To           *time.Time
	Page         shared.Page
}

// Totais e agrupamentos dos relatórios financeiros (valores em centavos).
type Summary struct {
	PaidCents    int64
	PendingCents int64
	PaidCount    int
	PendingCount int
}

type GroupTotal struct {
	Key          string
	Label        string
	PaidCents    int64
	PendingCents int64
}

type PaymentRepository interface {
	Create(ctx context.Context, p *Payment) error
	ByID(ctx context.Context, id uuid.UUID) (*Payment, error)
	Update(ctx context.Context, p *Payment) error
	List(ctx context.Context, f PaymentFilter) ([]PaymentView, int64, error)
	Summary(ctx context.Context, f PaymentFilter) (Summary, error)
	// GroupBy agrupa por "event", "freelancer" ou "month".
	GroupBy(ctx context.Context, f PaymentFilter, by string) ([]GroupTotal, error)
	ActiveTotalForWorker(ctx context.Context, workerID uuid.UUID) (int64, error)
}

type ReviewRepository interface {
	Create(ctx context.Context, r *Review) error
	ForUser(ctx context.Context, userID uuid.UUID, page shared.Page) ([]ReviewView, int64, error)
	ByWorker(ctx context.Context, workerID uuid.UUID) ([]Review, error)
	// RecomputeRating atualiza média e contagem no perfil do avaliado.
	RecomputeRating(ctx context.Context, userID uuid.UUID, role string) error
	PendingFor(ctx context.Context, userID uuid.UUID, role string) ([]PendingReview, error)
}

type WorkRepository interface {
	Context(ctx context.Context, workerID uuid.UUID) (*WorkContext, error)
}

var (
	ErrPaymentNotFound  = shared.NewNotFound("PAYMENT_NOT_FOUND", "Pagamento não encontrado.")
	ErrPaymentState     = shared.NewBusinessRule("PAYMENT_STATE", "Este pagamento não pode ser alterado no status atual.")
	ErrWorkNotPayable   = shared.NewBusinessRule("WORK_NOT_PAYABLE", "Só é possível registrar pagamento de trabalhos confirmados ou concluídos.")
	ErrWorkNotCompleted = shared.NewBusinessRule("WORK_NOT_COMPLETED", "Avaliações só podem ser feitas após o trabalho ser concluído.")
	ErrAlreadyReviewed  = shared.NewConflict("ALREADY_REVIEWED", "Você já avaliou este trabalho.")
	ErrNotParticipant   = shared.NewForbidden("NOT_PARTICIPANT", "Somente quem participou do trabalho pode avaliá-lo.")
)

func ValidateRating(r int) error {
	if r < 1 || r > 5 {
		return shared.NewValidation("VALIDATION_ERROR", "Dados inválidos.",
			shared.FieldError{Field: "rating", Message: "a nota vai de 1 a 5"})
	}
	return nil
}

func ValidateAmount(cents int64) error {
	if cents <= 0 || cents > 100_000_000 { // até R$ 1 milhão por lançamento
		return shared.NewValidation("VALIDATION_ERROR", "Dados inválidos.",
			shared.FieldError{Field: "amount_cents", Message: "valor deve ser positivo"})
	}
	return nil
}
