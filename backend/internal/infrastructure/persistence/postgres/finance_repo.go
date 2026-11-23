package postgres

import (
	"context"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/will-ferr/Freela-Eventos/backend/internal/domain/finance"
	"github.com/will-ferr/Freela-Eventos/backend/internal/domain/shared"
)

type PaymentRepo struct{ base }

func NewPaymentRepo(db *gorm.DB) *PaymentRepo { return &PaymentRepo{base{db}} }

func (r *PaymentRepo) Create(ctx context.Context, p *finance.Payment) error {
	return translate(r.conn(ctx).Table("payments").Create(p).Error, nil)
}

func (r *PaymentRepo) ByID(ctx context.Context, id uuid.UUID) (*finance.Payment, error) {
	var p finance.Payment
	err := forUpdate(r.conn(ctx).Table("payments")).Where("id = ?", id).Take(&p).Error
	return &p, translate(err, finance.ErrPaymentNotFound)
}

func (r *PaymentRepo) Update(ctx context.Context, p *finance.Payment) error {
	return translate(r.conn(ctx).Table("payments").Where("id = ?", p.ID).
		Select("status", "method", "paid_at", "notes", "due_date").Updates(p).Error, nil)
}

func (r *PaymentRepo) filtered(ctx context.Context, f finance.PaymentFilter) *gorm.DB {
	q := r.conn(ctx).Table("payments p").
		Joins("JOIN event_workers w ON w.id = p.event_worker_id").
		Joins("JOIN users u ON u.id = w.freelancer_id").
		Joins("JOIN events e ON e.id = w.event_id").
		Joins("JOIN establishments es ON es.id = e.establishment_id").
		Joins("JOIN opportunities o ON o.id = w.opportunity_id")
	if f.FreelancerID != nil {
		q = q.Where("w.freelancer_id = ?", *f.FreelancerID)
	}
	if f.ContractorID != nil {
		q = q.Where("es.contractor_id = ?", *f.ContractorID)
	}
	if f.EventID != nil {
		q = q.Where("w.event_id = ?", *f.EventID)
	}
	if f.Status != "" {
		q = q.Where("p.status = ?", f.Status)
	}
	// Período: pagos pela data de pagamento; pendentes pela data do trabalho.
	if f.From != nil {
		q = q.Where("COALESCE(p.paid_at, w.starts_at) >= ?", *f.From)
	}
	if f.To != nil {
		q = q.Where("COALESCE(p.paid_at, w.starts_at) < ?", *f.To)
	}
	return q
}

func (r *PaymentRepo) List(ctx context.Context, f finance.PaymentFilter) ([]finance.PaymentView, int64, error) {
	q := r.filtered(ctx, f)
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	p := f.Page.Normalize()
	var out []finance.PaymentView
	err := q.Select(`p.*, w.freelancer_id, u.name AS freelancer_name, e.id AS event_id, e.name AS event_name,
		o.title AS opportunity_title, w.starts_at AS work_starts_at`).
		Order("p.created_at DESC").Limit(p.Limit).Offset(p.Offset).Find(&out).Error
	return out, total, err
}

func (r *PaymentRepo) Summary(ctx context.Context, f finance.PaymentFilter) (finance.Summary, error) {
	var s finance.Summary
	err := r.filtered(ctx, f).Select(`
		COALESCE(sum(p.amount_cents) FILTER (WHERE p.status = 'paid'), 0) AS paid_cents,
		COALESCE(sum(p.amount_cents) FILTER (WHERE p.status = 'pending'), 0) AS pending_cents,
		count(*) FILTER (WHERE p.status = 'paid') AS paid_count,
		count(*) FILTER (WHERE p.status = 'pending') AS pending_count`).Scan(&s).Error
	return s, err
}

func (r *PaymentRepo) GroupBy(ctx context.Context, f finance.PaymentFilter, by string) ([]finance.GroupTotal, error) {
	var key, label string
	switch by {
	case "event":
		key, label = "e.id::text", "max(e.name)"
	case "freelancer":
		key, label = "u.id::text", "max(u.name)"
	default: // month
		key, label = "to_char(COALESCE(p.paid_at, w.starts_at) AT TIME ZONE 'America/Sao_Paulo', 'YYYY-MM')", "''"
	}
	var out []finance.GroupTotal
	err := r.filtered(ctx, f).Select(key + ` AS key, ` + label + ` AS label,
		COALESCE(sum(p.amount_cents) FILTER (WHERE p.status = 'paid'), 0) AS paid_cents,
		COALESCE(sum(p.amount_cents) FILTER (WHERE p.status = 'pending'), 0) AS pending_cents`).
		Where("p.status <> 'cancelled'").Group(key).Order(key).Limit(500).Scan(&out).Error
	return out, err
}

func (r *PaymentRepo) ActiveTotalForWorker(ctx context.Context, workerID uuid.UUID) (int64, error) {
	var total int64
	err := r.conn(ctx).Table("payments").Select("COALESCE(sum(amount_cents), 0)").
		Where("event_worker_id = ? AND status <> 'cancelled'", workerID).Scan(&total).Error
	return total, err
}

type ReviewRepo struct{ base }

func NewReviewRepo(db *gorm.DB) *ReviewRepo { return &ReviewRepo{base{db}} }

func (r *ReviewRepo) Create(ctx context.Context, rv *finance.Review) error {
	return translate(r.conn(ctx).Table("reviews").Create(rv).Error, nil)
}

func (r *ReviewRepo) ForUser(ctx context.Context, userID uuid.UUID, page shared.Page) ([]finance.ReviewView, int64, error) {
	var total int64
	if err := r.conn(ctx).Table("reviews").Where("reviewee_id = ?", userID).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	p := page.Normalize()
	var out []finance.ReviewView
	err := r.conn(ctx).Table("reviews rv").Select("rv.*, u.name AS reviewer_name, e.name AS event_name").
		Joins("JOIN users u ON u.id = rv.reviewer_id").
		Joins("JOIN event_workers w ON w.id = rv.event_worker_id").
		Joins("JOIN events e ON e.id = w.event_id").
		Where("rv.reviewee_id = ?", userID).Order("rv.created_at DESC").Limit(p.Limit).Offset(p.Offset).Find(&out).Error
	return out, total, err
}

func (r *ReviewRepo) ByWorker(ctx context.Context, workerID uuid.UUID) ([]finance.Review, error) {
	var out []finance.Review
	return out, r.conn(ctx).Table("reviews").Where("event_worker_id = ?", workerID).Find(&out).Error
}

// RecomputeRating recalcula a média a partir das avaliações (fonte única, sem contador divergente).
func (r *ReviewRepo) RecomputeRating(ctx context.Context, userID uuid.UUID, role string) error {
	table := "freelancer_profiles"
	if role == "contractor" {
		table = "contractor_profiles"
	}
	return r.conn(ctx).Exec(`UPDATE `+table+` p SET
		rating_avg = COALESCE((SELECT round(avg(rating)::numeric, 2) FROM reviews WHERE reviewee_id = p.user_id), 0),
		rating_count = (SELECT count(*) FROM reviews WHERE reviewee_id = p.user_id)
		WHERE p.user_id = ?`, userID).Error
}

func (r *ReviewRepo) PendingFor(ctx context.Context, userID uuid.UUID, role string) ([]finance.PendingReview, error) {
	var out []finance.PendingReview
	q := r.conn(ctx).Table("event_workers w").
		Joins("JOIN events e ON e.id = w.event_id").
		Joins("JOIN establishments es ON es.id = e.establishment_id").
		Where("w.status = 'completed' AND w.ends_at > now() - interval '60 days'").
		Where("NOT EXISTS (SELECT 1 FROM reviews rv WHERE rv.event_worker_id = w.id AND rv.reviewer_id = ?)", userID)
	if role == "freelancer" {
		q = q.Joins("JOIN users u ON u.id = es.contractor_id").Where("w.freelancer_id = ?", userID).
			Select("w.id AS worker_id, e.name AS event_name, es.contractor_id AS reviewee_id, u.name AS reviewee_name, w.ends_at AS work_ended_at")
	} else {
		q = q.Joins("JOIN users u ON u.id = w.freelancer_id").Where("es.contractor_id = ?", userID).
			Select("w.id AS worker_id, e.name AS event_name, w.freelancer_id AS reviewee_id, u.name AS reviewee_name, w.ends_at AS work_ended_at")
	}
	return out, q.Order("w.ends_at DESC").Limit(100).Scan(&out).Error
}

type WorkRepo struct{ base }

func NewWorkRepo(db *gorm.DB) *WorkRepo { return &WorkRepo{base{db}} }

func (r *WorkRepo) Context(ctx context.Context, workerID uuid.UUID) (*finance.WorkContext, error) {
	var c finance.WorkContext
	err := r.conn(ctx).Table("event_workers w").Select(`w.id AS worker_id, w.status AS worker_status, w.freelancer_id,
		es.contractor_id, e.name AS event_name, o.pay_amount_cents, o.pay_type, w.starts_at, w.ends_at`).
		Joins("JOIN events e ON e.id = w.event_id").
		Joins("JOIN establishments es ON es.id = e.establishment_id").
		Joins("JOIN opportunities o ON o.id = w.opportunity_id").
		Where("w.id = ?", workerID).Take(&c).Error
	return &c, translate(err, shared.NewNotFound("WORKER_NOT_FOUND", "Trabalho não encontrado."))
}
