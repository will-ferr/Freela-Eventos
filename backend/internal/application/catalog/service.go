// Package catalog implementa categorias, perfil profissional do freelancer e estabelecimentos.
package catalog

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	domain "github.com/will-ferr/Freela-Eventos/backend/internal/domain/catalog"
	"github.com/will-ferr/Freela-Eventos/backend/internal/domain/identity"
	"github.com/will-ferr/Freela-Eventos/backend/internal/domain/notify"
	"github.com/will-ferr/Freela-Eventos/backend/internal/domain/shared"
	"github.com/will-ferr/Freela-Eventos/backend/internal/domain/text"
)

// RelationChecker responde se um contratante já trabalhou (ou vai trabalhar) com o freelancer —
// só nesse caso ele vê telefone e e-mail.
type RelationChecker interface {
	HasWorkRelation(ctx context.Context, contractorID, freelancerID uuid.UUID) (bool, error)
}

type Deps struct {
	Tx             shared.Transactor
	Categories     domain.CategoryRepository
	Freelancers    domain.FreelancerDataRepository
	Establishments domain.EstablishmentRepository
	Users          identity.UserRepository
	Profiles       identity.ProfileRepository
	Relations      RelationChecker
	Audit          notify.Auditor
	Now            shared.Clock
}

type Service struct{ Deps }

func NewService(d Deps) *Service {
	if d.Now == nil {
		d.Now = shared.SystemClock
	}
	return &Service{d}
}

func invalid(field, msg string) error {
	return shared.NewValidation("VALIDATION_ERROR", "Dados inválidos.", shared.FieldError{Field: field, Message: msg})
}

// ---------- categorias ----------

func (s *Service) ListCategories(ctx context.Context, actor shared.Actor) ([]domain.Category, error) {
	return s.Categories.List(ctx, actor.IsAdmin())
}

type CategoryInput struct {
	Name, Description string
	IsActive          bool
}

func (s *Service) CreateCategory(ctx context.Context, actor shared.Actor, in CategoryInput) (*domain.Category, error) {
	name := strings.TrimSpace(in.Name)
	if l := len([]rune(name)); l < 2 || l > 80 {
		return nil, invalid("name", "de 2 a 80 caracteres")
	}
	c := &domain.Category{ID: uuid.New(), Name: name, Slug: domain.Slugify(name), Description: text.Ptr(in.Description), IsActive: true}
	return c, s.Tx.WithinTx(ctx, func(ctx context.Context) error {
		if err := s.Categories.Create(ctx, c); err != nil {
			return err
		}
		return s.Audit.Record(ctx, actor.UserID, "category_created", "category", c.ID, map[string]any{"name": name})
	})
}

func (s *Service) UpdateCategory(ctx context.Context, actor shared.Actor, id uuid.UUID, in CategoryInput) (*domain.Category, error) {
	name := strings.TrimSpace(in.Name)
	if l := len([]rune(name)); l < 2 || l > 80 {
		return nil, invalid("name", "de 2 a 80 caracteres")
	}
	var out *domain.Category
	err := s.Tx.WithinTx(ctx, func(ctx context.Context) error {
		c, err := s.Categories.ByID(ctx, id)
		if err != nil {
			return err
		}
		c.Name, c.Slug, c.Description, c.IsActive = name, domain.Slugify(name), text.Ptr(in.Description), in.IsActive
		out = c
		if err := s.Categories.Update(ctx, c); err != nil {
			return err
		}
		return s.Audit.Record(ctx, actor.UserID, "category_updated", "category", c.ID, map[string]any{"active": in.IsActive})
	})
	return out, err
}

// ---------- perfil profissional do freelancer ----------

type SkillInput struct {
	CategoryID      uuid.UUID
	YearsExperience int
}

type Professional struct {
	Skills       []domain.Skill
	Experiences  []domain.Experience
	Availability []domain.Availability
}

func (s *Service) Professional(ctx context.Context, freelancerID uuid.UUID) (*Professional, error) {
	sk, err := s.Freelancers.Skills(ctx, freelancerID)
	if err != nil {
		return nil, err
	}
	ex, err := s.Freelancers.Experiences(ctx, freelancerID)
	if err != nil {
		return nil, err
	}
	av, err := s.Freelancers.Availability(ctx, freelancerID)
	return &Professional{Skills: sk, Experiences: ex, Availability: av}, err
}

func (s *Service) SetSkills(ctx context.Context, actor shared.Actor, in []SkillInput) ([]domain.Skill, error) {
	if len(in) > 20 {
		return nil, invalid("skills", "no máximo 20 funções")
	}
	seen := map[uuid.UUID]bool{}
	skills := make([]domain.Skill, 0, len(in))
	for _, sk := range in {
		if seen[sk.CategoryID] {
			return nil, invalid("skills", "função repetida")
		}
		if sk.YearsExperience < 0 || sk.YearsExperience > 60 {
			return nil, invalid("years_experience", "de 0 a 60 anos")
		}
		seen[sk.CategoryID] = true
		skills = append(skills, domain.Skill{FreelancerID: actor.UserID, CategoryID: sk.CategoryID, YearsExperience: sk.YearsExperience})
	}
	return skills, s.Tx.WithinTx(ctx, func(ctx context.Context) error {
		for _, sk := range skills {
			c, err := s.Categories.ByID(ctx, sk.CategoryID)
			if err != nil {
				return err
			}
			if !c.IsActive {
				return invalid("skills", "a função “"+c.Name+"” não está mais disponível")
			}
		}
		return s.Freelancers.ReplaceSkills(ctx, actor.UserID, skills)
	})
}

type ExperienceInput struct {
	Title, Company, Description string
	StartDate                   time.Time
	EndDate                     *time.Time
}

func (s *Service) AddExperience(ctx context.Context, actor shared.Actor, in ExperienceInput) (*domain.Experience, error) {
	if l := len([]rune(strings.TrimSpace(in.Title))); l < 2 || l > 120 {
		return nil, invalid("title", "de 2 a 120 caracteres")
	}
	if in.StartDate.IsZero() || in.StartDate.After(s.Now()) {
		return nil, invalid("start_date", "informe uma data de início no passado")
	}
	if in.EndDate != nil && in.EndDate.Before(in.StartDate) {
		return nil, invalid("end_date", "o fim deve ser depois do início")
	}
	e := &domain.Experience{ID: uuid.New(), FreelancerID: actor.UserID, Title: strings.TrimSpace(in.Title),
		Company: text.Ptr(in.Company), Description: text.Ptr(in.Description), StartDate: in.StartDate, EndDate: in.EndDate}
	return e, s.Freelancers.CreateExperience(ctx, e)
}

func (s *Service) DeleteExperience(ctx context.Context, actor shared.Actor, id uuid.UUID) error {
	ok, err := s.Freelancers.DeleteExperience(ctx, actor.UserID, id)
	if err == nil && !ok {
		return shared.NewNotFound("EXPERIENCE_NOT_FOUND", "Experiência não encontrada.")
	}
	return err
}

func (s *Service) SetAvailability(ctx context.Context, actor shared.Actor, items []domain.Availability) ([]domain.Availability, error) {
	if err := domain.ValidateAvailability(items); err != nil {
		return nil, err
	}
	for i := range items {
		items[i].ID, items[i].FreelancerID = uuid.New(), actor.UserID
	}
	return items, s.Tx.WithinTx(ctx, func(ctx context.Context) error {
		return s.Freelancers.ReplaceAvailability(ctx, actor.UserID, items)
	})
}

// FreelancerView é o perfil visto por outra pessoa. Contato só aparece com autorização.
type FreelancerView struct {
	User         identity.User
	Profile      identity.FreelancerProfile
	Professional Professional
	ShowContact  bool
}

func (s *Service) FreelancerProfile(ctx context.Context, viewer shared.Actor, id uuid.UUID) (*FreelancerView, error) {
	u, err := s.Users.ByID(ctx, id)
	if err != nil || u.Role != identity.RoleFreelancer {
		return nil, identity.ErrUserNotFound
	}
	p, err := s.Profiles.Freelancer(ctx, id)
	if err != nil {
		return nil, err
	}
	prof, err := s.Professional(ctx, id)
	if err != nil {
		return nil, err
	}
	show := viewer.IsAdmin() || viewer.UserID == id
	if !show && viewer.Role == string(identity.RoleContractor) {
		if show, err = s.Relations.HasWorkRelation(ctx, viewer.UserID, id); err != nil {
			return nil, err
		}
	}
	return &FreelancerView{User: *u, Profile: *p, Professional: *prof, ShowContact: show}, nil
}

// ---------- estabelecimentos ----------

type EstablishmentInput struct {
	Name, Kind, Phone, Street, Number, District, City, State, ZipCode string
	Latitude, Longitude                                               *float64
}

func (in EstablishmentInput) apply(e *domain.Establishment) {
	zip := strings.ReplaceAll(strings.ReplaceAll(in.ZipCode, "-", ""), ".", "")
	e.Name, e.Kind, e.Phone = strings.TrimSpace(in.Name), in.Kind, text.Ptr(in.Phone)
	e.Street, e.Number, e.District = strings.TrimSpace(in.Street), text.Ptr(in.Number), text.Ptr(in.District)
	e.City, e.State, e.ZipCode = strings.TrimSpace(in.City), in.State, text.Ptr(zip)
	e.Latitude, e.Longitude = in.Latitude, in.Longitude
}

func (s *Service) CreateEstablishment(ctx context.Context, actor shared.Actor, in EstablishmentInput) (*domain.Establishment, error) {
	e := &domain.Establishment{ID: uuid.New(), ContractorID: actor.UserID}
	in.apply(e)
	if err := domain.ValidateEstablishment(e); err != nil {
		return nil, err
	}
	return e, s.Establishments.Create(ctx, e)
}

// OwnedEstablishment carrega o estabelecimento garantindo que pertence ao ator (admin vê todos).
func (s *Service) OwnedEstablishment(ctx context.Context, actor shared.Actor, id uuid.UUID) (*domain.Establishment, error) {
	e, err := s.Establishments.ByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if !actor.IsAdmin() && e.ContractorID != actor.UserID {
		return nil, domain.ErrEstablishmentNotFound // não revela que o recurso existe
	}
	return e, nil
}

func (s *Service) UpdateEstablishment(ctx context.Context, actor shared.Actor, id uuid.UUID, in EstablishmentInput) (*domain.Establishment, error) {
	e, err := s.OwnedEstablishment(ctx, actor, id)
	if err != nil {
		return nil, err
	}
	in.apply(e)
	if err := domain.ValidateEstablishment(e); err != nil {
		return nil, err
	}
	return e, s.Establishments.Update(ctx, e)
}

func (s *Service) DeleteEstablishment(ctx context.Context, actor shared.Actor, id uuid.UUID) error {
	return s.Tx.WithinTx(ctx, func(ctx context.Context) error {
		e, err := s.OwnedEstablishment(ctx, actor, id)
		if err != nil {
			return err
		}
		active, err := s.Establishments.HasActiveEvents(ctx, id)
		if err != nil {
			return err
		}
		if active {
			return shared.NewBusinessRule("HAS_ACTIVE_EVENTS", "Cancele ou conclua os eventos deste estabelecimento antes de excluí-lo.")
		}
		now := s.Now()
		e.DeletedAt = &now // exclusão lógica: o histórico de eventos continua íntegro
		if err := s.Establishments.Update(ctx, e); err != nil {
			return err
		}
		return s.Audit.Record(ctx, actor.UserID, "establishment_deleted", "establishment", e.ID, nil)
	})
}

func (s *Service) ListEstablishments(ctx context.Context, actor shared.Actor, query string, page shared.Page) ([]domain.Establishment, int64, error) {
	f := domain.EstablishmentFilter{Query: query, Page: page}
	if !actor.IsAdmin() {
		f.ContractorID = &actor.UserID
	}
	return s.Establishments.List(ctx, f)
}
