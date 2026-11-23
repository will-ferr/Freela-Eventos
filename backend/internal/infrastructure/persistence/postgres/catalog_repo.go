package postgres

import (
	"context"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/will-ferr/Freela-Eventos/backend/internal/domain/catalog"
)

type CategoryRepo struct{ base }

func NewCategoryRepo(db *gorm.DB) *CategoryRepo { return &CategoryRepo{base{db}} }

func (r *CategoryRepo) List(ctx context.Context, includeInactive bool) ([]catalog.Category, error) {
	q := r.conn(ctx).Table("professional_categories").Where("deleted_at IS NULL")
	if !includeInactive {
		q = q.Where("is_active")
	}
	var out []catalog.Category
	return out, q.Order("name").Find(&out).Error
}

func (r *CategoryRepo) ByID(ctx context.Context, id uuid.UUID) (*catalog.Category, error) {
	var c catalog.Category
	err := r.conn(ctx).Table("professional_categories").Where("id = ? AND deleted_at IS NULL", id).Take(&c).Error
	return &c, translate(err, catalog.ErrCategoryNotFound)
}

func (r *CategoryRepo) Create(ctx context.Context, c *catalog.Category) error {
	return translate(r.conn(ctx).Table("professional_categories").Create(c).Error, nil)
}

func (r *CategoryRepo) Update(ctx context.Context, c *catalog.Category) error {
	return translate(r.conn(ctx).Table("professional_categories").Where("id = ?", c.ID).
		Select("name", "slug", "description", "is_active").Updates(c).Error, nil)
}

type FreelancerDataRepo struct{ base }

func NewFreelancerDataRepo(db *gorm.DB) *FreelancerDataRepo { return &FreelancerDataRepo{base{db}} }

func (r *FreelancerDataRepo) Skills(ctx context.Context, id uuid.UUID) ([]catalog.Skill, error) {
	var out []catalog.Skill
	return out, r.conn(ctx).Table("freelancer_skills").Where("freelancer_id = ?", id).Find(&out).Error
}

func (r *FreelancerDataRepo) ReplaceSkills(ctx context.Context, id uuid.UUID, skills []catalog.Skill) error {
	db := r.conn(ctx)
	if err := db.Exec("DELETE FROM freelancer_skills WHERE freelancer_id = ?", id).Error; err != nil {
		return err
	}
	if len(skills) == 0 {
		return nil
	}
	return translate(db.Table("freelancer_skills").Create(&skills).Error, catalog.ErrCategoryNotFound)
}

func (r *FreelancerDataRepo) Experiences(ctx context.Context, id uuid.UUID) ([]catalog.Experience, error) {
	var out []catalog.Experience
	return out, r.conn(ctx).Table("freelancer_experiences").Where("freelancer_id = ?", id).
		Order("start_date DESC").Find(&out).Error
}

func (r *FreelancerDataRepo) CreateExperience(ctx context.Context, e *catalog.Experience) error {
	return translate(r.conn(ctx).Table("freelancer_experiences").Create(e).Error, nil)
}

func (r *FreelancerDataRepo) DeleteExperience(ctx context.Context, freelancerID, id uuid.UUID) (bool, error) {
	res := r.conn(ctx).Exec("DELETE FROM freelancer_experiences WHERE id = ? AND freelancer_id = ?", id, freelancerID)
	return res.RowsAffected > 0, res.Error
}

func (r *FreelancerDataRepo) Availability(ctx context.Context, id uuid.UUID) ([]catalog.Availability, error) {
	var out []catalog.Availability
	return out, r.conn(ctx).Table("availabilities").
		Select("id, freelancer_id, weekday, to_char(start_time, 'HH24:MI') AS start_time, to_char(end_time, 'HH24:MI') AS end_time").
		Where("freelancer_id = ?", id).Order("weekday, start_time").Find(&out).Error
}

func (r *FreelancerDataRepo) ReplaceAvailability(ctx context.Context, id uuid.UUID, items []catalog.Availability) error {
	db := r.conn(ctx)
	if err := db.Exec("DELETE FROM availabilities WHERE freelancer_id = ?", id).Error; err != nil {
		return err
	}
	if len(items) == 0 {
		return nil
	}
	return translate(db.Table("availabilities").Create(&items).Error, nil)
}

type EstablishmentRepo struct{ base }

func NewEstablishmentRepo(db *gorm.DB) *EstablishmentRepo { return &EstablishmentRepo{base{db}} }

func (r *EstablishmentRepo) Create(ctx context.Context, e *catalog.Establishment) error {
	return translate(r.conn(ctx).Table("establishments").Create(e).Error, nil)
}

func (r *EstablishmentRepo) ByID(ctx context.Context, id uuid.UUID) (*catalog.Establishment, error) {
	var e catalog.Establishment
	err := r.conn(ctx).Table("establishments").Where("id = ? AND deleted_at IS NULL", id).Take(&e).Error
	return &e, translate(err, catalog.ErrEstablishmentNotFound)
}

func (r *EstablishmentRepo) Update(ctx context.Context, e *catalog.Establishment) error {
	return translate(r.conn(ctx).Table("establishments").Where("id = ?", e.ID).
		Select("name", "kind", "phone", "street", "number", "district", "city", "state", "zip_code",
			"latitude", "longitude", "deleted_at").Updates(e).Error, nil)
}

func (r *EstablishmentRepo) List(ctx context.Context, f catalog.EstablishmentFilter) ([]catalog.Establishment, int64, error) {
	q := r.conn(ctx).Table("establishments").Where("deleted_at IS NULL")
	if f.ContractorID != nil {
		q = q.Where("contractor_id = ?", *f.ContractorID)
	}
	if f.Query != "" {
		q = q.Where("(name ILIKE ? OR city ILIKE ?)", "%"+f.Query+"%", "%"+f.Query+"%")
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	p := f.Page.Normalize()
	var out []catalog.Establishment
	return out, total, q.Order("name").Limit(p.Limit).Offset(p.Offset).Find(&out).Error
}

func (r *EstablishmentRepo) HasActiveEvents(ctx context.Context, id uuid.UUID) (bool, error) {
	var n int64
	err := r.conn(ctx).Table("events").
		Where("establishment_id = ? AND deleted_at IS NULL AND status IN ('scheduled','in_progress')", id).Count(&n).Error
	return n > 0, err
}
