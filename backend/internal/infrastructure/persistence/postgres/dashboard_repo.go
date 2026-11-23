package postgres

import (
	"context"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/will-ferr/Freela-Eventos/backend/internal/application/dashboard"
)

type DashboardRepo struct{ base }

func NewDashboardRepo(db *gorm.DB) *DashboardRepo { return &DashboardRepo{base{db}} }

func (r *DashboardRepo) Freelancer(ctx context.Context, id uuid.UUID, monthStart time.Time) (dashboard.FreelancerStats, error) {
	var s dashboard.FreelancerStats
	err := r.conn(ctx).Raw(`SELECT
		(SELECT count(*) FROM applications WHERE freelancer_id = @id AND status = 'pending') AS pending_applications,
		(SELECT count(*) FROM event_workers WHERE freelancer_id = @id AND status = 'completed') AS completed_works,
		(SELECT COALESCE(sum(p.amount_cents), 0) FROM payments p JOIN event_workers w ON w.id = p.event_worker_id
			WHERE w.freelancer_id = @id AND p.status = 'paid' AND p.paid_at >= @month) AS earned_month_cents,
		(SELECT COALESCE(sum(p.amount_cents), 0) FROM payments p JOIN event_workers w ON w.id = p.event_worker_id
			WHERE w.freelancer_id = @id AND p.status = 'pending') AS pending_cents,
		(SELECT count(*) FROM availabilities WHERE freelancer_id = @id) AS availability_slots,
		COALESCE((SELECT rating_avg FROM freelancer_profiles WHERE user_id = @id), 0) AS rating_avg,
		COALESCE((SELECT rating_count FROM freelancer_profiles WHERE user_id = @id), 0) AS rating_count`,
		map[string]any{"id": id, "month": monthStart}).Scan(&s).Error
	return s, err
}

func (r *DashboardRepo) Contractor(ctx context.Context, id uuid.UUID, monthStart time.Time) (dashboard.ContractorStats, error) {
	var s dashboard.ContractorStats
	err := r.conn(ctx).Raw(`WITH mine AS (
			SELECT e.id FROM events e JOIN establishments es ON es.id = e.establishment_id
			WHERE es.contractor_id = @id AND e.deleted_at IS NULL)
		SELECT
		(SELECT count(*) FROM events WHERE id IN (SELECT id FROM mine) AND status IN ('scheduled','in_progress')) AS active_events,
		(SELECT count(*) FROM opportunities WHERE event_id IN (SELECT id FROM mine) AND status = 'open'
			AND deleted_at IS NULL) AS open_opportunities,
		(SELECT count(*) FROM applications a JOIN opportunities o ON o.id = a.opportunity_id
			WHERE o.event_id IN (SELECT id FROM mine) AND a.status = 'pending') AS pending_applications,
		(SELECT count(DISTINCT freelancer_id) FROM event_workers WHERE event_id IN (SELECT id FROM mine)
			AND status = 'confirmed' AND ends_at > now()) AS hired_professionals,
		(SELECT COALESCE(sum(p.amount_cents), 0) FROM payments p JOIN event_workers w ON w.id = p.event_worker_id
			WHERE w.event_id IN (SELECT id FROM mine) AND p.status = 'paid' AND p.paid_at >= @month) AS spent_month_cents,
		(SELECT COALESCE(sum(p.amount_cents), 0) FROM payments p JOIN event_workers w ON w.id = p.event_worker_id
			WHERE w.event_id IN (SELECT id FROM mine) AND p.status = 'pending') AS pending_cents`,
		map[string]any{"id": id, "month": monthStart}).Scan(&s).Error
	return s, err
}

func (r *DashboardRepo) Admin(ctx context.Context) (dashboard.AdminStats, error) {
	var s dashboard.AdminStats
	err := r.conn(ctx).Raw(`SELECT
		(SELECT count(*) FROM users WHERE role = 'freelancer' AND deleted_at IS NULL) AS freelancers,
		(SELECT count(*) FROM users WHERE role = 'contractor' AND deleted_at IS NULL) AS contractors,
		(SELECT count(*) FROM events WHERE deleted_at IS NULL) AS events,
		(SELECT count(*) FROM event_workers WHERE status = 'completed') AS completed_works,
		(SELECT COALESCE(sum(amount_cents), 0) FROM payments WHERE status = 'paid') AS paid_cents,
		(SELECT count(*) FROM opportunities WHERE status = 'open' AND deleted_at IS NULL) AS open_opportunities`).Scan(&s).Error
	return s, err
}

// Growth: série mensal de cadastros, trabalhos concluídos e volume pago (fuso de Brasília).
func (r *DashboardRepo) Growth(ctx context.Context, months int) ([]dashboard.MonthPoint, error) {
	var out []dashboard.MonthPoint
	err := r.conn(ctx).Raw(`WITH m AS (
			SELECT generate_series(date_trunc('month', now() AT TIME ZONE 'America/Sao_Paulo') - (? - 1) * interval '1 month',
				date_trunc('month', now() AT TIME ZONE 'America/Sao_Paulo'), interval '1 month') AS month)
		SELECT to_char(m.month, 'YYYY-MM') AS month,
			(SELECT count(*) FROM users u WHERE u.role = 'freelancer'
				AND date_trunc('month', u.created_at AT TIME ZONE 'America/Sao_Paulo') = m.month) AS freelancers,
			(SELECT count(*) FROM users u WHERE u.role = 'contractor'
				AND date_trunc('month', u.created_at AT TIME ZONE 'America/Sao_Paulo') = m.month) AS contractors,
			(SELECT count(*) FROM event_workers w WHERE w.status = 'completed'
				AND date_trunc('month', w.ends_at AT TIME ZONE 'America/Sao_Paulo') = m.month) AS works,
			(SELECT COALESCE(sum(p.amount_cents), 0) FROM payments p WHERE p.status = 'paid'
				AND date_trunc('month', p.paid_at AT TIME ZONE 'America/Sao_Paulo') = m.month) AS paid_cents
		FROM m ORDER BY m.month`, months).Scan(&out).Error
	return out, err
}
