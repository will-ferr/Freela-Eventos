// Package finance implementa pagamentos, relatórios financeiros e avaliações.
package finance

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	domain "github.com/will-ferr/Freela-Eventos/backend/internal/domain/finance"
	"github.com/will-ferr/Freela-Eventos/backend/internal/domain/notify"
	"github.com/will-ferr/Freela-Eventos/backend/internal/domain/shared"
	"github.com/will-ferr/Freela-Eventos/backend/internal/domain/staffing"
	"github.com/will-ferr/Freela-Eventos/backend/internal/domain/text"
)

type Deps struct {
	Tx       shared.Transactor
	Payments domain.PaymentRepository
	Reviews  domain.ReviewRepository
	Work     domain.WorkRepository
	Notifier notify.Notifier
	Audit    notify.Auditor
	Now      shared.Clock
}

type Service struct{ Deps }

func NewService(d Deps) *Service {
	if d.Now == nil {
		d.Now = shared.SystemClock
	}
	return &Service{d}
}

func brl(cents int64) string {
	s := fmt.Sprintf("%d,%02d", cents/100, cents%100)
	return "R$ " + s
}

// ownWork garante que o contratante é dono do evento do trabalho.
func (s *Service) ownWork(ctx context.Context, actor shared.Actor, workerID uuid.UUID) (*domain.WorkContext, error) {
	w, err := s.Work.Context(ctx, workerID)
	if err != nil {
		return nil, err
	}
	if !actor.IsAdmin() && w.ContractorID != actor.UserID {
		return nil, shared.NewNotFound("WORKER_NOT_FOUND", "Trabalho não encontrado.")
	}
	return w, nil
}

// ======================= PAGAMENTOS =======================

type PaymentInput struct {
	WorkerID    uuid.UUID
	AmountCents int64
	Method      string
	DueDate     *time.Time
	Notes       string
	Paid        bool
}

func validMethod(m string) error {
	if m != "" && domain.PaymentMethods[m] == "" {
		return shared.NewValidation("VALIDATION_ERROR", "Dados inválidos.",
			shared.FieldError{Field: "method", Message: "use pix, cash, bank_transfer ou other"})
	}
	return nil
}

// RegisterPayment registra um pagamento (pendente ou já pago) vinculado a um trabalho.
// Sem valor informado, usa o valor calculado pela remuneração da vaga.
func (s *Service) RegisterPayment(ctx context.Context, actor shared.Actor, in PaymentInput) (*domain.Payment, error) {
	if err := validMethod(in.Method); err != nil {
		return nil, err
	}
	var p *domain.Payment
	var work *domain.WorkContext
	err := s.Tx.WithinTx(ctx, func(ctx context.Context) error {
		var err error
		if work, err = s.ownWork(ctx, actor, in.WorkerID); err != nil {
			return err
		}
		if work.WorkerStatus != staffing.WorkerConfirmed && work.WorkerStatus != staffing.WorkerCompleted {
			return domain.ErrWorkNotPayable
		}
		amount := in.AmountCents
		if amount == 0 {
			amount = staffing.EstimatedPayCents(work.PayType, work.PayAmountCents, work.StartsAt, work.EndsAt)
		}
		if err := domain.ValidateAmount(amount); err != nil {
			return err
		}
		p = &domain.Payment{ID: uuid.New(), EventWorkerID: work.WorkerID, AmountCents: amount, Status: domain.PaymentPending,
			Method: text.Ptr(in.Method), DueDate: in.DueDate, Notes: text.Ptr(in.Notes), CreatedBy: actor.UserID}
		if in.Paid {
			now := s.Now()
			p.Status, p.PaidAt = domain.PaymentPaid, &now
		}
		if err := s.Payments.Create(ctx, p); err != nil {
			return err
		}
		return s.Audit.Record(ctx, actor.UserID, "payment_registered", "payment", p.ID,
			map[string]any{"amount_cents": amount, "status": p.Status})
	})
	if err != nil {
		return nil, err
	}
	title := "Pagamento registrado"
	if p.Status == domain.PaymentPaid {
		title = "Pagamento recebido"
	}
	s.Notifier.Notify(ctx, work.FreelancerID, "payment_"+p.Status, title,
		fmt.Sprintf("%s referente a “%s”.", brl(p.AmountCents), work.EventName), "/financeiro")
	return p, nil
}

func (s *Service) MarkPaid(ctx context.Context, actor shared.Actor, id uuid.UUID, method string) (*domain.Payment, error) {
	if err := validMethod(method); err != nil {
		return nil, err
	}
	var p *domain.Payment
	var work *domain.WorkContext
	err := s.Tx.WithinTx(ctx, func(ctx context.Context) error {
		var err error
		if p, err = s.Payments.ByID(ctx, id); err != nil {
			return err
		}
		if work, err = s.ownWork(ctx, actor, p.EventWorkerID); err != nil {
			return domain.ErrPaymentNotFound
		}
		if p.Status != domain.PaymentPending {
			return domain.ErrPaymentState
		}
		now := s.Now()
		p.Status, p.PaidAt = domain.PaymentPaid, &now
		if method != "" {
			p.Method = &method
		}
		if err := s.Payments.Update(ctx, p); err != nil {
			return err
		}
		return s.Audit.Record(ctx, actor.UserID, "payment_paid", "payment", p.ID, nil)
	})
	if err != nil {
		return nil, err
	}
	s.Notifier.Notify(ctx, work.FreelancerID, "payment_paid", "Pagamento recebido",
		fmt.Sprintf("%s referente a “%s”.", brl(p.AmountCents), work.EventName), "/financeiro")
	return p, nil
}

// CancelPayment não apaga: muda o status e registra o motivo na auditoria.
func (s *Service) CancelPayment(ctx context.Context, actor shared.Actor, id uuid.UUID, reason string) error {
	if len([]rune(strings.TrimSpace(reason))) < 5 {
		return staffing.ErrReasonRequired
	}
	return s.Tx.WithinTx(ctx, func(ctx context.Context) error {
		p, err := s.Payments.ByID(ctx, id)
		if err != nil {
			return err
		}
		if _, err := s.ownWork(ctx, actor, p.EventWorkerID); err != nil {
			return domain.ErrPaymentNotFound
		}
		if p.Status != domain.PaymentPending {
			return domain.ErrPaymentState
		}
		p.Status = domain.PaymentCancelled
		if err := s.Payments.Update(ctx, p); err != nil {
			return err
		}
		return s.Audit.Record(ctx, actor.UserID, "payment_cancelled", "payment", p.ID, map[string]any{"reason": reason})
	})
}

func (s *Service) scope(actor shared.Actor, f domain.PaymentFilter) domain.PaymentFilter {
	switch actor.Role {
	case "freelancer":
		f.FreelancerID, f.ContractorID = &actor.UserID, nil
	case "contractor":
		f.ContractorID, f.FreelancerID = &actor.UserID, nil
	}
	return f
}

func (s *Service) ListPayments(ctx context.Context, actor shared.Actor, f domain.PaymentFilter) ([]domain.PaymentView, int64, error) {
	return s.Payments.List(ctx, s.scope(actor, f))
}

type Report struct {
	Summary      domain.Summary
	ByEvent      []domain.GroupTotal
	ByMonth      []domain.GroupTotal
	ByFreelancer []domain.GroupTotal
}

// Report monta o relatório do período: freelancer vê recebidos/pendentes por evento e mês;
// contratante vê gastos por evento, por profissional e por mês.
func (s *Service) Report(ctx context.Context, actor shared.Actor, from, to *time.Time) (*Report, error) {
	f := s.scope(actor, domain.PaymentFilter{From: from, To: to})
	sum, err := s.Payments.Summary(ctx, f)
	if err != nil {
		return nil, err
	}
	r := &Report{Summary: sum}
	if r.ByEvent, err = s.Payments.GroupBy(ctx, f, "event"); err != nil {
		return nil, err
	}
	if r.ByMonth, err = s.Payments.GroupBy(ctx, f, "month"); err != nil {
		return nil, err
	}
	if actor.Role != "freelancer" {
		if r.ByFreelancer, err = s.Payments.GroupBy(ctx, f, "freelancer"); err != nil {
			return nil, err
		}
	}
	return r, nil
}

// ======================= AVALIAÇÕES =======================

func (s *Service) CreateReview(ctx context.Context, actor shared.Actor, workerID uuid.UUID, rating int, comment string) (*domain.Review, error) {
	if err := domain.ValidateRating(rating); err != nil {
		return nil, err
	}
	if len([]rune(comment)) > 1000 {
		return nil, shared.NewValidation("VALIDATION_ERROR", "Dados inválidos.",
			shared.FieldError{Field: "comment", Message: "no máximo 1000 caracteres"})
	}
	var rv *domain.Review
	var revieweeRole, eventName string
	err := s.Tx.WithinTx(ctx, func(ctx context.Context) error {
		w, err := s.Work.Context(ctx, workerID)
		if err != nil {
			return err
		}
		var reviewee uuid.UUID
		switch actor.UserID {
		case w.FreelancerID:
			reviewee, revieweeRole = w.ContractorID, "contractor"
		case w.ContractorID:
			reviewee, revieweeRole = w.FreelancerID, "freelancer"
		default:
			return domain.ErrNotParticipant
		}
		if w.WorkerStatus != staffing.WorkerCompleted {
			return domain.ErrWorkNotCompleted
		}
		eventName = w.EventName
		rv = &domain.Review{ID: uuid.New(), EventWorkerID: w.WorkerID, ReviewerID: actor.UserID, RevieweeID: reviewee,
			Rating: rating, Comment: text.Ptr(comment)}
		if err := s.Reviews.Create(ctx, rv); err != nil { // UNIQUE: uma avaliação por direção
			return err
		}
		return s.Reviews.RecomputeRating(ctx, reviewee, revieweeRole)
	})
	if err != nil {
		return nil, err
	}
	s.Notifier.Notify(ctx, rv.RevieweeID, "review_received", "Você recebeu uma avaliação",
		fmt.Sprintf("Nota %d por “%s”.", rating, eventName), "/avaliacoes")
	return rv, nil
}

func (s *Service) ReviewsFor(ctx context.Context, userID uuid.UUID, page shared.Page) ([]domain.ReviewView, int64, error) {
	return s.Reviews.ForUser(ctx, userID, page)
}

func (s *Service) PendingReviews(ctx context.Context, actor shared.Actor) ([]domain.PendingReview, error) {
	return s.Reviews.PendingFor(ctx, actor.UserID, actor.Role)
}
