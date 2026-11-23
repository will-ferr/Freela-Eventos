// Package identity implementa cadastro, login, sessão (refresh com rotação) e perfis.
package identity

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	domain "github.com/will-ferr/Freela-Eventos/backend/internal/domain/identity"
	"github.com/will-ferr/Freela-Eventos/backend/internal/domain/notify"
	"github.com/will-ferr/Freela-Eventos/backend/internal/domain/shared"
	"github.com/will-ferr/Freela-Eventos/backend/internal/domain/text"
)

type Hasher interface {
	Hash(pw string) (string, error)
	Compare(hash, pw string) bool
	CompareDummy(pw string)
}

// RefreshTokens gera tokens opacos e o hash guardado no banco (implementado em infrastructure/security).
type RefreshTokens interface {
	New() (raw, hash string, err error)
	Hash(raw string) string
}

// Issuer emite o access token; o ator carrega papel, e-mail verificado e se a
// sessão foi aberta com segundo fator.
type Issuer interface {
	Issue(a shared.Actor, now time.Time) (string, error)
	AccessTTL() time.Duration
}

type Deps struct {
	Tx         shared.Transactor
	Users      domain.UserRepository
	Profiles   domain.ProfileRepository
	Tokens     domain.TokenRepository
	UserTokens domain.UserTokenRepository
	Hasher     Hasher
	Issuer     Issuer
	RefreshGen RefreshTokens
	Audit      notify.Auditor
	Mailer     Mailer
	TOTP       TOTP
	Box        SecretBox
	Photos     AvatarStore
	Log        *slog.Logger
	AppURL     string // base dos links enviados por e-mail (ex.: https://app.workevent.com.br)
	SyncMail   bool   // testes: envia e-mail na própria requisição
	RefreshTTL time.Duration
	Now        shared.Clock
}

type Service struct{ Deps }

func NewService(d Deps) *Service {
	if d.Now == nil {
		d.Now = shared.SystemClock
	}
	return &Service{d}
}

type Session struct {
	AccessToken    string
	ExpiresIn      int
	RefreshToken   string
	RefreshExpires time.Time
	User           domain.User
}

type RegisterInput struct {
	Name, Email, Password, Phone, Role string
}

func (s *Service) Register(ctx context.Context, in RegisterInput, userAgent string) (*Session, error) {
	in.Email = domain.NormalizeEmail(in.Email)
	role := domain.Role(in.Role)
	if !domain.SelfRegistrable(role) {
		return nil, shared.NewValidation("VALIDATION_ERROR", "Dados inválidos.",
			shared.FieldError{Field: "role", Message: "escolha contractor ou freelancer"})
	}
	if l := len([]rune(strings.TrimSpace(in.Name))); l < 2 || l > 120 {
		return nil, shared.NewValidation("VALIDATION_ERROR", "Dados inválidos.",
			shared.FieldError{Field: "name", Message: "informe seu nome"})
	}
	if err := domain.ValidateEmail(in.Email); err != nil {
		return nil, err
	}
	if err := domain.ValidatePassword(in.Password); err != nil {
		return nil, err
	}
	hash, err := s.Hasher.Hash(in.Password)
	if err != nil {
		return nil, err
	}
	now := s.Now()
	u := &domain.User{ID: uuid.New(), Email: in.Email, PasswordHash: hash, Name: strings.TrimSpace(in.Name),
		Phone: text.Ptr(in.Phone), Role: role, Status: domain.StatusActive, LastLoginAt: &now}

	var sess *Session
	var verifyRaw string
	err = s.Tx.WithinTx(ctx, func(ctx context.Context) error {
		if err := s.Users.Create(ctx, u); err != nil {
			return err
		}
		if role == domain.RoleFreelancer {
			if err := s.Profiles.CreateFreelancer(ctx, &domain.FreelancerProfile{UserID: u.ID}); err != nil {
				return err
			}
		} else if err := s.Profiles.CreateContractor(ctx, &domain.ContractorProfile{UserID: u.ID}); err != nil {
			return err
		}
		if verifyRaw, err = s.issueToken(ctx, u.ID, domain.PurposeEmailVerify, verifyTTL); err != nil {
			return err
		}
		sess, err = s.newSession(ctx, u, uuid.New(), userAgent, false)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.sendVerification(ctx, u, verifyRaw) // depois do commit
	return sess, nil
}

// LoginResult traz a sessão ou, se a conta usa verificação em duas etapas, o
// desafio a ser trocado por uma sessão em CompleteMFA.
type LoginResult struct {
	Session      *Session
	MFAChallenge string
}

func (s *Service) Login(ctx context.Context, email, password, userAgent string) (*LoginResult, error) {
	u, err := s.Users.ByEmail(ctx, domain.NormalizeEmail(email))
	if err != nil {
		s.Hasher.CompareDummy(password) // mesmo custo de tempo para e-mail inexistente
		return nil, domain.ErrInvalidCredentials
	}
	if !s.Hasher.Compare(u.PasswordHash, password) {
		return nil, domain.ErrInvalidCredentials
	}
	if u.Status != domain.StatusActive {
		return nil, domain.ErrUserSuspended
	}
	if u.MFAEnabled() {
		challenge, err := s.issueToken(ctx, u.ID, domain.PurposeMFALogin, mfaChallengeTTL)
		if err != nil {
			return nil, err
		}
		return &LoginResult{MFAChallenge: challenge}, nil
	}
	now := s.Now()
	u.LastLoginAt = &now
	var sess *Session
	err = s.Tx.WithinTx(ctx, func(ctx context.Context) error {
		if err := s.Users.Update(ctx, u); err != nil {
			return err
		}
		sess, err = s.newSession(ctx, u, uuid.New(), userAgent, false)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &LoginResult{Session: sess}, nil
}

// Refresh troca o refresh token por um novo (rotação). Reapresentar um token já
// trocado indica roubo: a família inteira é revogada e todas as sessões dela caem.
func (s *Service) Refresh(ctx context.Context, raw, userAgent string) (*Session, error) {
	if raw == "" {
		return nil, domain.ErrSessionInvalid
	}
	var sess *Session
	reused := false
	err := s.Tx.WithinTx(ctx, func(ctx context.Context) error {
		t, err := s.Tokens.ByHash(ctx, s.RefreshGen.Hash(raw))
		if err != nil {
			return domain.ErrSessionInvalid
		}
		now := s.Now()
		if t.RevokedAt != nil {
			if t.ReplacedBy != nil {
				reused = true // commit da revogação acontece; o erro é devolvido depois
				if err := s.Tokens.RevokeFamily(ctx, t.FamilyID, now); err != nil {
					return err
				}
				return s.Audit.Record(ctx, t.UserID, "refresh_token_reuse", "user", t.UserID,
					map[string]any{"family_id": t.FamilyID})
			}
			return domain.ErrSessionInvalid
		}
		if !now.Before(t.ExpiresAt) {
			return domain.ErrSessionInvalid
		}
		u, err := s.Users.ByID(ctx, t.UserID)
		if err != nil || u.Status != domain.StatusActive {
			return domain.ErrSessionInvalid
		}
		sess, err = s.newSession(ctx, u, t.FamilyID, userAgent, t.MFA)
		if err != nil {
			return err
		}
		newT, err := s.Tokens.ByHash(ctx, s.RefreshGen.Hash(sess.RefreshToken))
		if err != nil {
			return err
		}
		return s.Tokens.MarkRotated(ctx, t.ID, newT.ID, now)
	})
	if reused {
		return nil, domain.ErrSessionInvalid
	}
	return sess, err
}

func (s *Service) Logout(ctx context.Context, raw string) error {
	if raw == "" {
		return nil
	}
	return s.Tx.WithinTx(ctx, func(ctx context.Context) error {
		t, err := s.Tokens.ByHash(ctx, s.RefreshGen.Hash(raw))
		if err != nil {
			return nil // já inválido: logout é idempotente
		}
		return s.Tokens.RevokeFamily(ctx, t.FamilyID, s.Now())
	})
}

func (s *Service) newSession(ctx context.Context, u *domain.User, family uuid.UUID, ua string, mfa bool) (*Session, error) {
	now := s.Now()
	access, err := s.Issuer.Issue(shared.Actor{UserID: u.ID, Role: string(u.Role), EmailVerified: u.EmailVerified(), MFA: mfa}, now)
	if err != nil {
		return nil, err
	}
	raw, hash, err := s.RefreshGen.New()
	if err != nil {
		return nil, err
	}
	if len(ua) > 300 {
		ua = ua[:300]
	}
	t := &domain.RefreshToken{ID: uuid.New(), UserID: u.ID, FamilyID: family, TokenHash: hash,
		ExpiresAt: now.Add(s.RefreshTTL), UserAgent: text.Ptr(ua), MFA: mfa}
	if err := s.Tokens.Create(ctx, t); err != nil {
		return nil, err
	}
	return &Session{AccessToken: access, ExpiresIn: int(s.Issuer.AccessTTL().Seconds()), RefreshToken: raw,
		RefreshExpires: t.ExpiresAt, User: *u}, nil
}

// ---------- conta e perfis ----------

type Me struct {
	User              domain.User
	Freelancer        *domain.FreelancerProfile
	Contractor        *domain.ContractorProfile
	RecoveryCodesLeft int64
}

func (s *Service) Me(ctx context.Context, actor shared.Actor) (*Me, error) {
	u, err := s.Users.ByID(ctx, actor.UserID)
	if err != nil {
		return nil, err
	}
	me := &Me{User: *u}
	if u.MFAEnabled() {
		if me.RecoveryCodesLeft, err = s.UserTokens.CountValid(ctx, u.ID, domain.PurposeMFARecovery, s.Now()); err != nil {
			return nil, err
		}
	}
	switch u.Role {
	case domain.RoleFreelancer:
		me.Freelancer, err = s.Profiles.Freelancer(ctx, u.ID)
	case domain.RoleContractor:
		me.Contractor, err = s.Profiles.Contractor(ctx, u.ID)
	}
	return me, err
}

type AccountInput struct {
	Name, Phone                string
	Bio, City, State, PhotoURL string
	CompanyName, Document      string
}

func (s *Service) UpdateAccount(ctx context.Context, actor shared.Actor, in AccountInput) (*Me, error) {
	if l := len([]rune(strings.TrimSpace(in.Name))); l < 2 || l > 120 {
		return nil, shared.NewValidation("VALIDATION_ERROR", "Dados inválidos.", shared.FieldError{Field: "name", Message: "informe seu nome"})
	}
	if in.State != "" && !shared.ValidState(in.State) {
		return nil, shared.NewValidation("VALIDATION_ERROR", "Dados inválidos.", shared.FieldError{Field: "state", Message: "UF inválida"})
	}
	doc := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, in.Document)
	if doc != "" && len(doc) != 11 && len(doc) != 14 {
		return nil, shared.NewValidation("VALIDATION_ERROR", "Dados inválidos.", shared.FieldError{Field: "document", Message: "CPF (11) ou CNPJ (14 dígitos)"})
	}
	if in.PhotoURL != "" && !strings.HasPrefix(in.PhotoURL, "https://") && (s.Photos == nil || !s.Photos.Owns(in.PhotoURL)) {
		return nil, shared.NewValidation("VALIDATION_ERROR", "Dados inválidos.", shared.FieldError{Field: "photo_url", Message: "use um link https://"})
	}
	state := strings.ToUpper(in.State)
	err := s.Tx.WithinTx(ctx, func(ctx context.Context) error {
		u, err := s.Users.ByID(ctx, actor.UserID)
		if err != nil {
			return err
		}
		u.Name, u.Phone = strings.TrimSpace(in.Name), text.Ptr(in.Phone)
		if err := s.Users.Update(ctx, u); err != nil {
			return err
		}
		switch u.Role {
		case domain.RoleFreelancer:
			return s.Profiles.SaveFreelancer(ctx, &domain.FreelancerProfile{UserID: u.ID, Bio: text.Ptr(in.Bio),
				City: text.Ptr(in.City), State: text.Ptr(state), PhotoURL: text.Ptr(in.PhotoURL)})
		case domain.RoleContractor:
			return s.Profiles.SaveContractor(ctx, &domain.ContractorProfile{UserID: u.ID,
				CompanyName: text.Ptr(in.CompanyName), Document: text.Ptr(doc), City: text.Ptr(in.City), State: text.Ptr(state)})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.Me(ctx, actor)
}

// ChangePassword encerra todas as outras sessões (revoga todos os refresh tokens).
func (s *Service) ChangePassword(ctx context.Context, actor shared.Actor, current, next string) error {
	if err := domain.ValidatePassword(next); err != nil {
		return err
	}
	return s.Tx.WithinTx(ctx, func(ctx context.Context) error {
		u, err := s.Users.ByID(ctx, actor.UserID)
		if err != nil {
			return err
		}
		if !s.Hasher.Compare(u.PasswordHash, current) {
			return shared.NewValidation("VALIDATION_ERROR", "Dados inválidos.",
				shared.FieldError{Field: "current_password", Message: "senha atual incorreta"})
		}
		if u.PasswordHash, err = s.Hasher.Hash(next); err != nil {
			return err
		}
		if err := s.Users.Update(ctx, u); err != nil {
			return err
		}
		return s.Tokens.RevokeAllForUser(ctx, u.ID, s.Now())
	})
}

// ---------- administração ----------

func (s *Service) ListUsers(ctx context.Context, f domain.UserFilter) ([]domain.User, int64, error) {
	return s.Users.List(ctx, f)
}

func (s *Service) SetUserStatus(ctx context.Context, actor shared.Actor, id uuid.UUID, status, reason string) (*domain.User, error) {
	if status != domain.StatusActive && status != domain.StatusSuspended {
		return nil, shared.NewValidation("VALIDATION_ERROR", "Dados inválidos.", shared.FieldError{Field: "status", Message: "active ou suspended"})
	}
	if id == actor.UserID {
		return nil, shared.NewBusinessRule("SELF_SUSPEND", "Você não pode alterar o status da própria conta.")
	}
	var out *domain.User
	err := s.Tx.WithinTx(ctx, func(ctx context.Context) error {
		u, err := s.Users.ByID(ctx, id)
		if err != nil {
			return err
		}
		if u.Role == domain.RoleAdmin {
			return shared.NewForbidden("ADMIN_PROTECTED", "Contas de administrador não podem ser suspensas pela API.")
		}
		u.Status = status
		if err := s.Users.Update(ctx, u); err != nil {
			return err
		}
		if status == domain.StatusSuspended {
			if err := s.Tokens.RevokeAllForUser(ctx, u.ID, s.Now()); err != nil {
				return err
			}
		}
		out = u
		return s.Audit.Record(ctx, actor.UserID, "user_status_"+status, "user", u.ID, map[string]any{"reason": reason})
	})
	return out, err
}

// EnsureAdmin cria o primeiro administrador (bootstrap por variáveis de ambiente).
func (s *Service) EnsureAdmin(ctx context.Context, email, name, password string) (bool, error) {
	exists, err := s.Users.AdminExists(ctx)
	if err != nil || exists {
		return false, err
	}
	email = domain.NormalizeEmail(email)
	if err := domain.ValidateEmail(email); err != nil {
		return false, err
	}
	if err := domain.ValidatePassword(password); err != nil {
		return false, err
	}
	hash, err := s.Hasher.Hash(password)
	if err != nil {
		return false, err
	}
	now := s.Now()
	return true, s.Users.Create(ctx, &domain.User{ID: uuid.New(), Email: email, PasswordHash: hash, Name: name,
		Role: domain.RoleAdmin, Status: domain.StatusActive, EmailVerifiedAt: &now})
}
