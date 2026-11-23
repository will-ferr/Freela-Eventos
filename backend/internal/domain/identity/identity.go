// Package identity contém usuários, perfis por papel e tokens de sessão.
package identity

import (
	"context"
	"net/mail"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"

	"github.com/will-ferr/Freela-Eventos/backend/internal/domain/shared"
)

type Role string

const (
	RoleAdmin      Role = "admin"
	RoleContractor Role = "contractor"
	RoleFreelancer Role = "freelancer"
)

const (
	StatusActive    = "active"
	StatusSuspended = "suspended"
)

type User struct {
	ID           uuid.UUID
	Email        string
	PasswordHash string `json:"-"`
	Name         string
	Phone        *string
	Role         Role
	Status       string
	LastLoginAt  *time.Time
	CreatedAt    time.Time
	UpdatedAt    time.Time
	DeletedAt    *time.Time `json:"-"`
}

type FreelancerProfile struct {
	UserID      uuid.UUID
	Bio         *string
	City        *string
	State       *string
	PhotoURL    *string
	RatingAvg   float64
	RatingCount int
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type ContractorProfile struct {
	UserID      uuid.UUID
	CompanyName *string
	Document    *string
	City        *string
	State       *string
	RatingAvg   float64
	RatingCount int
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type RefreshToken struct {
	ID         uuid.UUID
	UserID     uuid.UUID
	FamilyID   uuid.UUID
	TokenHash  string
	ExpiresAt  time.Time
	RevokedAt  *time.Time
	ReplacedBy *uuid.UUID
	UserAgent  *string
	CreatedAt  time.Time
}

type UserFilter struct {
	Role   string
	Status string
	Query  string
	Page   shared.Page
}

type UserRepository interface {
	Create(ctx context.Context, u *User) error
	ByID(ctx context.Context, id uuid.UUID) (*User, error)
	ByEmail(ctx context.Context, email string) (*User, error)
	Update(ctx context.Context, u *User) error
	List(ctx context.Context, f UserFilter) ([]User, int64, error)
	AdminExists(ctx context.Context) (bool, error)
}

type ProfileRepository interface {
	CreateFreelancer(ctx context.Context, p *FreelancerProfile) error
	CreateContractor(ctx context.Context, p *ContractorProfile) error
	Freelancer(ctx context.Context, userID uuid.UUID) (*FreelancerProfile, error)
	Contractor(ctx context.Context, userID uuid.UUID) (*ContractorProfile, error)
	SaveFreelancer(ctx context.Context, p *FreelancerProfile) error
	SaveContractor(ctx context.Context, p *ContractorProfile) error
}

type TokenRepository interface {
	Create(ctx context.Context, t *RefreshToken) error
	ByHash(ctx context.Context, hash string) (*RefreshToken, error)
	MarkRotated(ctx context.Context, id, replacedBy uuid.UUID, at time.Time) error
	RevokeFamily(ctx context.Context, familyID uuid.UUID, at time.Time) error
	RevokeAllForUser(ctx context.Context, userID uuid.UUID, at time.Time) error
}

// ---------- regras ----------

var (
	ErrInvalidCredentials = shared.NewUnauthorized("INVALID_CREDENTIALS", "E-mail ou senha incorretos.")
	ErrUserSuspended      = shared.NewForbidden("USER_SUSPENDED", "Sua conta está suspensa. Fale com o suporte.")
	ErrEmailTaken         = shared.NewConflict("EMAIL_TAKEN", "Já existe uma conta com este e-mail.")
	ErrSessionInvalid     = shared.NewUnauthorized("SESSION_INVALID", "Sessão expirada. Entre novamente.")
	ErrUserNotFound       = shared.NewNotFound("USER_NOT_FOUND", "Usuário não encontrado.")
)

func NormalizeEmail(email string) string { return strings.ToLower(strings.TrimSpace(email)) }

func ValidateEmail(email string) error {
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email || !strings.Contains(email[strings.LastIndex(email, "@"):], ".") {
		return shared.NewValidation("VALIDATION_ERROR", "Dados inválidos.",
			shared.FieldError{Field: "email", Message: "e-mail inválido"})
	}
	return nil
}

// ValidatePassword exige ao menos 8 caracteres com letra e número.
func ValidatePassword(pw string) error {
	var letter, digit bool
	for _, r := range pw {
		switch {
		case unicode.IsLetter(r):
			letter = true
		case unicode.IsDigit(r):
			digit = true
		}
	}
	if len([]rune(pw)) < 8 || len(pw) > 72 || !letter || !digit {
		return shared.NewValidation("VALIDATION_ERROR", "Dados inválidos.",
			shared.FieldError{Field: "password", Message: "use de 8 a 72 caracteres, com letras e números"})
	}
	return nil
}

// SelfRegistrable: administradores não se cadastram pela API pública.
func SelfRegistrable(r Role) bool { return r == RoleContractor || r == RoleFreelancer }
