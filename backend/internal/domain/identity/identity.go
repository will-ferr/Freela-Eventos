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

	EmailVerifiedAt *time.Time
	TOTPSecret      *string `json:"-"` // cifrado
	TOTPEnabledAt   *time.Time
	TOTPLastCounter int64
}

func (u *User) EmailVerified() bool { return u.EmailVerifiedAt != nil }
func (u *User) MFAEnabled() bool    { return u.TOTPEnabledAt != nil }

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
	MFA        bool // sessão aberta com segundo fator
	CreatedAt  time.Time
}

// Finalidades dos tokens de uso único.
const (
	PurposeEmailVerify   = "email_verify"
	PurposePasswordReset = "password_reset"
	PurposeMFALogin      = "mfa_login"
	PurposeMFARecovery   = "mfa_recovery"
)

type UserToken struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	Purpose   string
	TokenHash string
	ExpiresAt time.Time
	UsedAt    *time.Time
	CreatedAt time.Time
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
	// Lock lê o usuário com SELECT ... FOR UPDATE (alterações de segurança concorrentes).
	Lock(ctx context.Context, id uuid.UUID) (*User, error)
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

type UserTokenRepository interface {
	Create(ctx context.Context, t *UserToken) error
	// Find devolve um token válido (não usado, não expirado) sem consumi-lo.
	Find(ctx context.Context, purpose, hash string, now time.Time) (*UserToken, error)
	// Consume marca como usado de forma atômica: só uma requisição concorrente vence.
	Consume(ctx context.Context, purpose, hash string, now time.Time) (*UserToken, error)
	// ConsumeForUser é o Consume restrito a um usuário (códigos de recuperação).
	ConsumeForUser(ctx context.Context, userID uuid.UUID, purpose, hash string, now time.Time) (*UserToken, error)
	// Invalidate encerra os tokens ainda válidos de uma finalidade (ex.: link antigo de senha).
	Invalidate(ctx context.Context, userID uuid.UUID, purpose string, now time.Time) error
	CountValid(ctx context.Context, userID uuid.UUID, purpose string, now time.Time) (int64, error)
	LatestCreatedAt(ctx context.Context, userID uuid.UUID, purpose string) (*time.Time, error)
}

// ---------- regras ----------

var (
	ErrInvalidCredentials = shared.NewUnauthorized("INVALID_CREDENTIALS", "E-mail ou senha incorretos.")
	ErrUserSuspended      = shared.NewForbidden("USER_SUSPENDED", "Sua conta está suspensa. Fale com o suporte.")
	ErrEmailTaken         = shared.NewConflict("EMAIL_TAKEN", "Já existe uma conta com este e-mail.")
	ErrSessionInvalid     = shared.NewUnauthorized("SESSION_INVALID", "Sessão expirada. Entre novamente.")
	ErrUserNotFound       = shared.NewNotFound("USER_NOT_FOUND", "Usuário não encontrado.")
	ErrTokenInvalid       = shared.NewValidation("TOKEN_INVALID", "Link inválido ou expirado. Solicite um novo.")
	ErrMFAInvalid         = shared.NewUnauthorized("MFA_INVALID", "Código inválido. Confira o app autenticador.")
	ErrMFAChallenge       = shared.NewUnauthorized("MFA_CHALLENGE_EXPIRED", "A verificação expirou. Entre novamente.")
	ErrMFAAlreadyEnabled  = shared.NewConflict("MFA_ALREADY_ENABLED", "A verificação em duas etapas já está ativa.")
	ErrMFANotEnabled      = shared.NewBusinessRule("MFA_NOT_ENABLED", "A verificação em duas etapas não está ativa.")
	ErrMFANotStarted      = shared.NewBusinessRule("MFA_NOT_STARTED", "Gere o QR code antes de confirmar.")
	ErrTryLater           = shared.NewBusinessRule("TRY_LATER", "Aguarde um minuto antes de pedir outro e-mail.")
	ErrAlreadyVerified    = shared.NewBusinessRule("EMAIL_ALREADY_VERIFIED", "Seu e-mail já está confirmado.")
	ErrEmailNotVerified   = shared.NewForbidden("EMAIL_NOT_VERIFIED", "Confirme seu e-mail para continuar. Enviamos um link para sua caixa de entrada.")
	ErrMFARequired        = shared.NewForbidden("MFA_SETUP_REQUIRED", "Ative a verificação em duas etapas (em Minha conta) para acessar a administração.")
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
