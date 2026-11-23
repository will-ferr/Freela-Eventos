// Package catalog contém categorias profissionais, dados do perfil do freelancer
// (habilidades, experiências, disponibilidade) e estabelecimentos.
package catalog

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/will-ferr/Freela-Eventos/backend/internal/domain/shared"
	"github.com/will-ferr/Freela-Eventos/backend/internal/domain/text"
)

type Category struct {
	ID          uuid.UUID
	Name        string
	Slug        string
	Description *string
	IsActive    bool
	CreatedAt   time.Time
	UpdatedAt   time.Time
	DeletedAt   *time.Time
}

type Skill struct {
	FreelancerID    uuid.UUID
	CategoryID      uuid.UUID
	YearsExperience int
}

type Experience struct {
	ID           uuid.UUID
	FreelancerID uuid.UUID
	Title        string
	Company      *string
	Description  *string
	StartDate    time.Time
	EndDate      *time.Time
	CreatedAt    time.Time
}

// Availability é uma janela semanal recorrente. EndTime <= StartTime indica turno noturno
// (ex.: sexta 22:00 → 05:00).
type Availability struct {
	ID           uuid.UUID
	FreelancerID uuid.UUID
	Weekday      int
	StartTime    string // HH:MM
	EndTime      string
}

var EstablishmentKinds = map[string]string{
	"bar": "Bar", "pub": "Pub", "restaurant": "Restaurante", "nightclub": "Casa noturna",
	"venue": "Espaço de eventos", "festival": "Festival", "other": "Outro",
}

type Establishment struct {
	ID           uuid.UUID
	ContractorID uuid.UUID
	Name         string
	Kind         string
	Phone        *string
	Street       string
	Number       *string
	District     *string
	City         string
	State        string
	ZipCode      *string
	Latitude     *float64
	Longitude    *float64
	CreatedAt    time.Time
	UpdatedAt    time.Time
	DeletedAt    *time.Time
}

type CategoryRepository interface {
	List(ctx context.Context, includeInactive bool) ([]Category, error)
	ByID(ctx context.Context, id uuid.UUID) (*Category, error)
	Create(ctx context.Context, c *Category) error
	Update(ctx context.Context, c *Category) error
}

type FreelancerDataRepository interface {
	Skills(ctx context.Context, freelancerID uuid.UUID) ([]Skill, error)
	ReplaceSkills(ctx context.Context, freelancerID uuid.UUID, skills []Skill) error
	Experiences(ctx context.Context, freelancerID uuid.UUID) ([]Experience, error)
	CreateExperience(ctx context.Context, e *Experience) error
	DeleteExperience(ctx context.Context, freelancerID, id uuid.UUID) (bool, error)
	Availability(ctx context.Context, freelancerID uuid.UUID) ([]Availability, error)
	ReplaceAvailability(ctx context.Context, freelancerID uuid.UUID, items []Availability) error
}

type EstablishmentFilter struct {
	ContractorID *uuid.UUID
	Query        string
	Page         shared.Page
}

type EstablishmentRepository interface {
	Create(ctx context.Context, e *Establishment) error
	ByID(ctx context.Context, id uuid.UUID) (*Establishment, error)
	Update(ctx context.Context, e *Establishment) error
	List(ctx context.Context, f EstablishmentFilter) ([]Establishment, int64, error)
	HasActiveEvents(ctx context.Context, id uuid.UUID) (bool, error)
}

// ---------- regras ----------

var (
	ErrCategoryNotFound      = shared.NewNotFound("CATEGORY_NOT_FOUND", "Categoria não encontrada.")
	ErrEstablishmentNotFound = shared.NewNotFound("ESTABLISHMENT_NOT_FOUND", "Estabelecimento não encontrado.")
	ErrNotOwner              = shared.NewForbidden("NOT_OWNER", "Você não tem acesso a este recurso.")
)

var (
	hhmm = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)
	zip  = regexp.MustCompile(`^\d{8}$`)
)

func fieldErr(field, msg string) error {
	return shared.NewValidation("VALIDATION_ERROR", "Dados inválidos.", shared.FieldError{Field: field, Message: msg})
}

// ValidateAvailability rejeita horários inválidos e janelas repetidas no mesmo dia.
func ValidateAvailability(items []Availability) error {
	if len(items) > 50 {
		return fieldErr("availability", "no máximo 50 janelas")
	}
	seen := map[string]bool{}
	for i, a := range items {
		f := fmt.Sprintf("availability[%d]", i)
		if a.Weekday < 0 || a.Weekday > 6 {
			return fieldErr(f+".weekday", "dia da semana deve ser de 0 (domingo) a 6 (sábado)")
		}
		if !hhmm.MatchString(a.StartTime) || !hhmm.MatchString(a.EndTime) {
			return fieldErr(f, "use o formato HH:MM")
		}
		if a.StartTime == a.EndTime {
			return fieldErr(f, "início e fim não podem ser iguais")
		}
		key := fmt.Sprintf("%d-%s-%s", a.Weekday, a.StartTime, a.EndTime)
		if seen[key] {
			return fieldErr(f, "janela repetida")
		}
		seen[key] = true
	}
	return nil
}

// Covers informa se a disponibilidade cobre totalmente um turno [start, end) no fuso informado.
// Turnos que atravessam a meia-noite usam a janela do dia em que começam.
func Covers(items []Availability, start, end time.Time, loc *time.Location) bool {
	s, e := start.In(loc), end.In(loc)
	if e.Sub(s) > 24*time.Hour {
		return false
	}
	startMin := s.Hour()*60 + s.Minute()
	dur := int(e.Sub(s).Minutes())
	today := int(s.Weekday())
	yesterday := (today + 6) % 7
	for _, a := range items {
		from, to := minutes(a.StartTime), minutes(a.EndTime)
		overnight := to <= from
		if overnight {
			to += 24 * 60 // janela noturna
		}
		switch {
		case a.Weekday == today && startMin >= from && startMin+dur <= to:
			return true
		// Turno que começa de madrugada cabe na janela noturna do dia anterior
		// (ex.: disponível sexta 18:00–06:00 cobre sábado 01:00–05:00).
		case overnight && a.Weekday == yesterday && startMin+24*60 >= from && startMin+24*60+dur <= to:
			return true
		}
	}
	return false
}

func minutes(hm string) int {
	var h, m int
	_, _ = fmt.Sscanf(hm, "%d:%d", &h, &m)
	return h*60 + m
}

func ValidateEstablishment(e *Establishment) error {
	switch {
	case len(strings.TrimSpace(e.Name)) < 2:
		return fieldErr("name", "informe o nome")
	case EstablishmentKinds[e.Kind] == "":
		return fieldErr("kind", "tipo inválido")
	case strings.TrimSpace(e.Street) == "":
		return fieldErr("street", "informe o endereço")
	case strings.TrimSpace(e.City) == "":
		return fieldErr("city", "informe a cidade")
	case !shared.ValidState(e.State):
		return fieldErr("state", "UF inválida")
	case e.ZipCode != nil && !zip.MatchString(*e.ZipCode):
		return fieldErr("zip_code", "CEP deve ter 8 dígitos")
	case (e.Latitude == nil) != (e.Longitude == nil):
		return fieldErr("latitude", "informe latitude e longitude juntas")
	}
	e.State = strings.ToUpper(e.State)
	return nil
}

func Slugify(name string) string { return text.Slug(name) }
