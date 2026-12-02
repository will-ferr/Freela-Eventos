package postgres

import (
	"context"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/will-ferr/Freela-Eventos/backend/internal/domain/shared"
	"github.com/will-ferr/Freela-Eventos/backend/internal/domain/staffing"
)

// ---------- eventos ----------

type EventRepo struct{ base }

func NewEventRepo(db *gorm.DB) *EventRepo { return &EventRepo{base{db}} }

func (r *EventRepo) Create(ctx context.Context, e *staffing.Event) error {
	return translate(r.conn(ctx).Table("events").Create(e).Error, nil)
}

func (r *EventRepo) ByID(ctx context.Context, id uuid.UUID) (*staffing.Event, error) {
	var e staffing.Event
	err := r.conn(ctx).Table("events").Where("id = ? AND deleted_at IS NULL", id).Take(&e).Error
	return &e, translate(err, staffing.ErrEventNotFound)
}

func (r *EventRepo) Update(ctx context.Context, e *staffing.Event) error {
	return translate(r.conn(ctx).Table("events").Where("id = ?", e.ID).
		Select("name", "description", "starts_at", "ends_at", "status", "cancel_reason", "deleted_at").Updates(e).Error, nil)
}

func (r *EventRepo) ContractorOf(ctx context.Context, eventID uuid.UUID) (uuid.UUID, error) {
	// Escaneia para struct: o GORM trataria uuid.UUID ([16]byte) como lista de bytes.
	var row struct{ ContractorID uuid.UUID }
	err := r.conn(ctx).Raw(`SELECT es.contractor_id FROM events e JOIN establishments es ON es.id = e.establishment_id
		WHERE e.id = ? AND e.deleted_at IS NULL`, eventID).Scan(&row).Error
	if err == nil && row.ContractorID == uuid.Nil {
		return uuid.Nil, staffing.ErrEventNotFound
	}
	return row.ContractorID, err
}

func (r *EventRepo) List(ctx context.Context, contractorID, establishmentID *uuid.UUID, when string, now time.Time, page shared.Page) ([]staffing.EventSummary, int64, error) {
	// Sem Select("e.*") antes do Count: o GORM geraria COUNT("e"."*"), SQL inválido.
	q := r.conn(ctx).Table("events e").
		Joins("JOIN establishments es ON es.id = e.establishment_id").Where("e.deleted_at IS NULL")
	if contractorID != nil {
		q = q.Where("es.contractor_id = ?", *contractorID)
	}
	if establishmentID != nil {
		q = q.Where("e.establishment_id = ?", *establishmentID)
	}
	order := "e.starts_at DESC"
	switch when {
	case staffing.WhenUpcoming:
		q, order = q.Where("e.ends_at >= ?", now), "e.starts_at ASC" // o mais próximo primeiro
	case staffing.WhenPast:
		q = q.Where("e.ends_at < ?", now)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	p := page.Normalize()
	var out []staffing.EventSummary
	return out, total, q.Select(`e.*, es.name AS establishment_name,
		COALESCE((SELECT sum(o.slots) FROM opportunities o
			WHERE o.event_id = e.id AND o.deleted_at IS NULL AND o.status <> 'cancelled'), 0) AS slots,
		(SELECT count(*) FROM event_workers w JOIN opportunities o ON o.id = w.opportunity_id
			WHERE o.event_id = e.id AND w.status IN ('confirmed', 'completed')) AS filled_slots,
		(SELECT count(*) FROM applications a JOIN opportunities o ON o.id = a.opportunity_id
			WHERE o.event_id = e.id AND a.status = 'pending') AS pending_applications`).
		Order(order).Limit(p.Limit).Offset(p.Offset).Find(&out).Error
}

// ---------- oportunidades ----------

type OpportunityRepo struct{ base }

func NewOpportunityRepo(db *gorm.DB) *OpportunityRepo { return &OpportunityRepo{base{db}} }

func (r *OpportunityRepo) Create(ctx context.Context, o *staffing.Opportunity) error {
	return translate(r.conn(ctx).Table("opportunities").Create(o).Error, catalogNotFoundRef)
}

func (r *OpportunityRepo) ByID(ctx context.Context, id uuid.UUID) (*staffing.Opportunity, error) {
	var o staffing.Opportunity
	err := r.conn(ctx).Table("opportunities").Where("id = ? AND deleted_at IS NULL", id).Take(&o).Error
	return &o, translate(err, staffing.ErrOpportunityNotFound)
}

// ByIDForUpdate trava a linha até o fim da transação: duas aprovações simultâneas
// para a última vaga não conseguem passar juntas.
func (r *OpportunityRepo) ByIDForUpdate(ctx context.Context, id uuid.UUID) (*staffing.Opportunity, error) {
	var o staffing.Opportunity
	err := forUpdate(r.conn(ctx).Table("opportunities")).Where("id = ? AND deleted_at IS NULL", id).Take(&o).Error
	return &o, translate(err, staffing.ErrOpportunityNotFound)
}

func (r *OpportunityRepo) Update(ctx context.Context, o *staffing.Opportunity) error {
	return translate(r.conn(ctx).Table("opportunities").Where("id = ?", o.ID).
		Select("category_id", "title", "description", "requirements", "additional_info", "slots", "pay_amount_cents",
			"pay_type", "starts_at", "ends_at", "application_deadline", "status", "cancel_reason", "deleted_at").
		Updates(o).Error, nil)
}

const opportunityViewSelect = `o.*, e.name AS event_name, es.id AS establishment_id, es.name AS establishment_name,
	es.contractor_id, es.city, es.state, es.street, es.number, es.district, c.name AS category_name,
	(SELECT count(*) FROM event_workers w WHERE w.opportunity_id = o.id AND w.status IN ('confirmed','completed')) AS filled_slots,
	(SELECT count(*) FROM applications a WHERE a.opportunity_id = o.id AND a.status = 'pending') AS applications_count`

func (r *OpportunityRepo) viewQuery(ctx context.Context) *gorm.DB {
	return r.conn(ctx).Table("opportunities o").Select(opportunityViewSelect).
		Joins("JOIN events e ON e.id = o.event_id").
		Joins("JOIN establishments es ON es.id = e.establishment_id").
		Joins("JOIN professional_categories c ON c.id = o.category_id").
		Where("o.deleted_at IS NULL AND e.deleted_at IS NULL")
}

func (r *OpportunityRepo) View(ctx context.Context, id uuid.UUID) (*staffing.OpportunityView, error) {
	var v staffing.OpportunityView
	err := r.viewQuery(ctx).Where("o.id = ?", id).Take(&v).Error
	return &v, translate(err, staffing.ErrOpportunityNotFound)
}

func (r *OpportunityRepo) Search(ctx context.Context, s staffing.OpportunitySearch) ([]staffing.OpportunityView, int64, error) {
	q := r.viewQuery(ctx)
	if s.OnlyOpen {
		q = q.Where("o.status = 'open' AND o.application_deadline > now()")
	}
	if s.State != "" {
		q = q.Where("es.state = ?", s.State)
	}
	if s.City != "" {
		q = q.Where("es.city ILIKE ?", s.City)
	}
	if s.CategoryID != nil {
		q = q.Where("o.category_id = ?", *s.CategoryID)
	}
	if s.EstablishmentID != nil {
		q = q.Where("es.id = ?", *s.EstablishmentID)
	}
	if s.From != nil {
		q = q.Where("o.starts_at >= ?", *s.From)
	}
	if s.To != nil {
		q = q.Where("o.starts_at < ?", *s.To)
	}
	if s.MinPayCents > 0 {
		q = q.Where("o.pay_amount_cents >= ?", s.MinPayCents)
	}
	if s.PayType != "" {
		q = q.Where("o.pay_type = ?", s.PayType)
	}
	var total int64
	if err := r.conn(ctx).Table("(?) AS sub", q).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	p := s.Page.Normalize()
	var out []staffing.OpportunityView
	return out, total, q.Order("o.starts_at").Limit(p.Limit).Offset(p.Offset).Find(&out).Error
}

func (r *OpportunityRepo) ByEvent(ctx context.Context, eventID uuid.UUID) ([]staffing.Opportunity, error) {
	var out []staffing.Opportunity
	return out, r.conn(ctx).Table("opportunities").Where("event_id = ? AND deleted_at IS NULL", eventID).
		Order("starts_at").Find(&out).Error
}

// ---------- candidaturas ----------

type ApplicationRepo struct{ base }

func NewApplicationRepo(db *gorm.DB) *ApplicationRepo { return &ApplicationRepo{base{db}} }

func (r *ApplicationRepo) Create(ctx context.Context, a *staffing.Application) error {
	return translate(r.conn(ctx).Table("applications").Create(a).Error, nil)
}

func (r *ApplicationRepo) ByID(ctx context.Context, id uuid.UUID) (*staffing.Application, error) {
	var a staffing.Application
	err := forUpdate(r.conn(ctx).Table("applications")).Where("id = ?", id).Take(&a).Error
	return &a, translate(err, staffing.ErrApplicationNotFound)
}

func (r *ApplicationRepo) Update(ctx context.Context, a *staffing.Application) error {
	return r.conn(ctx).Table("applications").Where("id = ?", a.ID).
		Select("status", "decided_at", "decided_by", "decision_note").Updates(a).Error
}

const applicationViewSelect = `a.*, u.name AS freelancer_name, fp.city AS freelancer_city,
	fp.rating_avg AS freelancer_rating, fp.rating_count AS freelancer_reviews, o.title AS opportunity_title,
	e.name AS event_name, o.starts_at, o.ends_at, o.status AS opportunity_status`

func (r *ApplicationRepo) viewQuery(ctx context.Context) *gorm.DB {
	return r.conn(ctx).Table("applications a").Select(applicationViewSelect).
		Joins("JOIN users u ON u.id = a.freelancer_id").
		Joins("LEFT JOIN freelancer_profiles fp ON fp.user_id = a.freelancer_id").
		Joins("JOIN opportunities o ON o.id = a.opportunity_id").
		Joins("JOIN events e ON e.id = o.event_id")
}

func (r *ApplicationRepo) ByFreelancer(ctx context.Context, id uuid.UUID, page shared.Page) ([]staffing.ApplicationView, int64, error) {
	q := r.viewQuery(ctx).Where("a.freelancer_id = ?", id)
	var total int64
	if err := r.conn(ctx).Table("applications").Where("freelancer_id = ?", id).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	p := page.Normalize()
	var out []staffing.ApplicationView
	return out, total, q.Order("a.created_at DESC").Limit(p.Limit).Offset(p.Offset).Find(&out).Error
}

func (r *ApplicationRepo) ByOpportunity(ctx context.Context, id uuid.UUID, status string) ([]staffing.ApplicationView, error) {
	q := r.viewQuery(ctx).Where("a.opportunity_id = ?", id)
	if status != "" {
		q = q.Where("a.status = ?", status)
	}
	var out []staffing.ApplicationView
	return out, q.Order("a.created_at").Find(&out).Error
}

func (r *ApplicationRepo) CancelPendingByOpportunity(ctx context.Context, id uuid.UUID) error {
	return r.conn(ctx).Exec(`UPDATE applications SET status = 'cancelled' WHERE opportunity_id = ? AND status = 'pending'`,
		id).Error
}

func (r *ApplicationRepo) CancelPendingByEventStart(ctx context.Context, eventID uuid.UUID) error {
	return r.conn(ctx).Exec(`UPDATE applications SET status = 'cancelled' WHERE status = 'pending'
		AND opportunity_id IN (SELECT id FROM opportunities WHERE event_id = ?)`, eventID).Error
}

// ---------- escala ----------

type WorkerRepo struct{ base }

func NewWorkerRepo(db *gorm.DB) *WorkerRepo { return &WorkerRepo{base{db}} }

func (r *WorkerRepo) Create(ctx context.Context, w *staffing.Worker) error {
	return translate(r.conn(ctx).Table("event_workers").Create(w).Error, nil)
}

func (r *WorkerRepo) ByID(ctx context.Context, id uuid.UUID) (*staffing.Worker, error) {
	var w staffing.Worker
	err := forUpdate(r.conn(ctx).Table("event_workers")).Where("id = ?", id).Take(&w).Error
	return &w, translate(err, staffing.ErrWorkerNotFound)
}

func (r *WorkerRepo) Update(ctx context.Context, w *staffing.Worker) error {
	return translate(r.conn(ctx).Table("event_workers").Where("id = ?", w.ID).
		Select("status", "cancel_reason").Updates(w).Error, nil)
}

func (r *WorkerRepo) CountActive(ctx context.Context, opportunityID uuid.UUID) (int, error) {
	var n int64
	err := r.conn(ctx).Table("event_workers").
		Where("opportunity_id = ? AND status IN ('confirmed','completed')", opportunityID).Count(&n).Error
	return int(n), err
}

func (r *WorkerRepo) Overlapping(ctx context.Context, freelancerID uuid.UUID, start, end time.Time) ([]staffing.Worker, error) {
	var out []staffing.Worker
	return out, r.conn(ctx).Table("event_workers").
		Where("freelancer_id = ? AND status IN ('confirmed','completed') AND starts_at < ? AND ends_at > ?",
			freelancerID, end, start).Find(&out).Error
}

func (r *WorkerRepo) ByEvent(ctx context.Context, eventID uuid.UUID) ([]staffing.Worker, error) {
	var out []staffing.Worker
	return out, r.conn(ctx).Table("event_workers").Where("event_id = ?", eventID).Find(&out).Error
}

func (r *WorkerRepo) Schedule(ctx context.Context, f staffing.ScheduleFilter) ([]staffing.ScheduleItem, error) {
	q := r.conn(ctx).Table("event_workers w").Select(`w.id AS worker_id, w.status AS worker_status, w.freelancer_id,
		u.name AS freelancer_name, o.id AS opportunity_id, o.title AS opportunity_title, c.name AS category_name,
		e.id AS event_id, e.name AS event_name, e.status AS event_status, es.id AS establishment_id,
		es.name AS establishment_name, es.city, w.starts_at, w.ends_at, o.pay_amount_cents, o.pay_type,
		COALESCE(at.status, 'pending') AS attendance_status, at.check_in_at, at.check_out_at,
		COALESCE(at.late_minutes, 0) AS late_minutes`).
		Joins("JOIN users u ON u.id = w.freelancer_id").
		Joins("JOIN opportunities o ON o.id = w.opportunity_id").
		Joins("JOIN professional_categories c ON c.id = o.category_id").
		Joins("JOIN events e ON e.id = w.event_id").
		Joins("JOIN establishments es ON es.id = e.establishment_id").
		Joins("LEFT JOIN attendances at ON at.event_worker_id = w.id").
		Where("w.starts_at < ? AND w.ends_at > ?", f.To, f.From)
	if !f.IncludeCancelled {
		q = q.Where("w.status <> 'cancelled'")
	}
	if f.FreelancerID != nil {
		q = q.Where("w.freelancer_id = ?", *f.FreelancerID)
	}
	if f.ContractorID != nil {
		q = q.Where("es.contractor_id = ?", *f.ContractorID)
	}
	if f.EstablishmentID != nil {
		q = q.Where("es.id = ?", *f.EstablishmentID)
	}
	if f.EventID != nil {
		q = q.Where("e.id = ?", *f.EventID)
	}
	var out []staffing.ScheduleItem
	return out, q.Order("w.starts_at, u.name").Limit(2000).Find(&out).Error
}

// ---------- presença ----------

type AttendanceRepo struct{ base }

func NewAttendanceRepo(db *gorm.DB) *AttendanceRepo { return &AttendanceRepo{base{db}} }

func (r *AttendanceRepo) Create(ctx context.Context, a *staffing.Attendance) error {
	return r.conn(ctx).Table("attendances").Create(a).Error
}

func (r *AttendanceRepo) ByWorker(ctx context.Context, workerID uuid.UUID) (*staffing.Attendance, error) {
	var a staffing.Attendance
	err := forUpdate(r.conn(ctx).Table("attendances")).Where("event_worker_id = ?", workerID).Take(&a).Error
	return &a, translate(err, staffing.ErrWorkerNotFound)
}

func (r *AttendanceRepo) Update(ctx context.Context, a *staffing.Attendance) error {
	return translate(r.conn(ctx).Table("attendances").Where("id = ?", a.ID).
		Select("check_in_at", "check_out_at", "status", "late_minutes", "method", "latitude", "longitude",
			"confirmed_by", "confirmed_at", "notes").Updates(a).Error, nil)
}

var catalogNotFoundRef = shared.NewValidation("INVALID_REFERENCE", "Categoria ou evento inexistente.")

// HasWorkRelation: o contratante tem (ou teve) esse freelancer na escala de um dos seus eventos,
// ou recebeu candidatura dele. Só então pode ver dados de contato.
func (r *WorkerRepo) HasWorkRelation(ctx context.Context, contractorID, freelancerID uuid.UUID) (bool, error) {
	var ok bool
	err := r.conn(ctx).Raw(`SELECT EXISTS (
		SELECT 1 FROM applications a
		JOIN opportunities o ON o.id = a.opportunity_id
		JOIN events e ON e.id = o.event_id
		JOIN establishments es ON es.id = e.establishment_id
		WHERE a.freelancer_id = ? AND es.contractor_id = ?)`, freelancerID, contractorID).Scan(&ok).Error
	return ok, err
}
