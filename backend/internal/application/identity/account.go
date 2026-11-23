package identity

import (
	"context"
	"io"
	"strings"
	"time"

	"github.com/google/uuid"

	domain "github.com/will-ferr/Freela-Eventos/backend/internal/domain/identity"
	"github.com/will-ferr/Freela-Eventos/backend/internal/domain/shared"
	"github.com/will-ferr/Freela-Eventos/backend/internal/domain/text"
)

const (
	verifyTTL        = 24 * time.Hour
	resetTTL         = time.Hour
	mfaChallengeTTL  = 5 * time.Minute
	emailCooldown    = time.Minute
	recoveryCodes    = 10
	recoveryValidity = 100 * 365 * 24 * time.Hour // não expiram; só são consumidos
)

// ---------- portas ----------

type Email struct{ To, Subject, Text, HTML string }

type Mailer interface {
	Send(ctx context.Context, e Email) error
}

type TOTP interface {
	NewSecret() (string, error)
	URI(secret, account string) string
	Verify(secret, code string, now time.Time, lastCounter int64) (int64, bool)
	NewRecoveryCode() (string, error)
	NormalizeRecoveryCode(code string) string
}

// SecretBox cifra o segredo TOTP antes de ir para o banco.
type SecretBox interface {
	Seal(plain string) (string, error)
	Open(sealed string) (string, error)
}

// AvatarStore valida, normaliza (recorta/redimensiona, remove metadados) e guarda fotos.
type AvatarStore interface {
	SaveAvatar(ctx context.Context, r io.Reader) (url string, err error)
	Delete(url string)
	Owns(url string) bool
}

// ---------- verificação de e-mail ----------

// issueToken cria um token de uso único e devolve o valor bruto (vai no link/no cliente).
func (s *Service) issueToken(ctx context.Context, userID uuid.UUID, purpose string, ttl time.Duration) (string, error) {
	raw, hash, err := s.RefreshGen.New()
	if err != nil {
		return "", err
	}
	now := s.Now()
	return raw, s.UserTokens.Create(ctx, &domain.UserToken{ID: uuid.New(), UserID: userID, Purpose: purpose,
		TokenHash: hash, ExpiresAt: now.Add(ttl), CreatedAt: now})
}

func (s *Service) sendVerification(ctx context.Context, u *domain.User, raw string) {
	s.send(ctx, verificationEmail(u.Name, u.Email, s.AppURL+"/verificar-email?token="+raw))
}

// ResendVerification envia um novo link (o anterior deixa de valer). Limite: 1 por minuto.
func (s *Service) ResendVerification(ctx context.Context, actor shared.Actor) error {
	var u *domain.User
	var raw string
	err := s.Tx.WithinTx(ctx, func(ctx context.Context) error {
		var err error
		if u, err = s.Users.ByID(ctx, actor.UserID); err != nil {
			return err
		}
		if u.EmailVerified() {
			return domain.ErrAlreadyVerified
		}
		if err := s.cooldown(ctx, u.ID, domain.PurposeEmailVerify); err != nil {
			return err
		}
		if err := s.UserTokens.Invalidate(ctx, u.ID, domain.PurposeEmailVerify, s.Now()); err != nil {
			return err
		}
		raw, err = s.issueToken(ctx, u.ID, domain.PurposeEmailVerify, verifyTTL)
		return err
	})
	if err == nil {
		s.sendVerification(ctx, u, raw)
	}
	return err
}

func (s *Service) cooldown(ctx context.Context, userID uuid.UUID, purpose string) error {
	last, err := s.UserTokens.LatestCreatedAt(ctx, userID, purpose)
	if err != nil {
		return err
	}
	if last != nil && s.Now().Sub(*last) < emailCooldown {
		return domain.ErrTryLater
	}
	return nil
}

// VerifyEmail consome o token do link. Depois, o cliente renova a sessão para o
// access token refletir a verificação.
func (s *Service) VerifyEmail(ctx context.Context, raw string) error {
	return s.Tx.WithinTx(ctx, func(ctx context.Context) error {
		t, err := s.UserTokens.Consume(ctx, domain.PurposeEmailVerify, s.RefreshGen.Hash(raw), s.Now())
		if err != nil {
			return err
		}
		u, err := s.Users.ByID(ctx, t.UserID)
		if err != nil {
			return err
		}
		if !u.EmailVerified() {
			now := s.Now()
			u.EmailVerifiedAt = &now
			return s.Users.Update(ctx, u)
		}
		return nil
	})
}

// ---------- redefinição de senha ----------

// ForgotPassword nunca revela se o e-mail existe: a resposta é sempre a mesma e o
// envio acontece em segundo plano (o tempo de resposta também não denuncia).
func (s *Service) ForgotPassword(ctx context.Context, email string) error {
	u, err := s.Users.ByEmail(ctx, domain.NormalizeEmail(email))
	if err != nil || u.Status != domain.StatusActive {
		return nil
	}
	var raw string
	err = s.Tx.WithinTx(ctx, func(ctx context.Context) error {
		if err := s.cooldown(ctx, u.ID, domain.PurposePasswordReset); err != nil {
			return err
		}
		if err := s.UserTokens.Invalidate(ctx, u.ID, domain.PurposePasswordReset, s.Now()); err != nil {
			return err
		}
		raw, err = s.issueToken(ctx, u.ID, domain.PurposePasswordReset, resetTTL)
		return err
	})
	if err != nil {
		return nil //nolint:nilerr // cooldown e falhas não podem vazar a existência da conta
	}
	s.send(ctx, resetEmail(u.Name, u.Email, s.AppURL+"/redefinir-senha?token="+raw))
	return nil
}

// ResetPassword troca a senha, encerra todas as sessões e confirma o e-mail
// (quem recebeu o link prova ser dono da caixa).
func (s *Service) ResetPassword(ctx context.Context, raw, password string) error {
	if err := domain.ValidatePassword(password); err != nil {
		return err
	}
	hash, err := s.Hasher.Hash(password)
	if err != nil {
		return err
	}
	return s.Tx.WithinTx(ctx, func(ctx context.Context) error {
		now := s.Now()
		t, err := s.UserTokens.Consume(ctx, domain.PurposePasswordReset, s.RefreshGen.Hash(raw), now)
		if err != nil {
			return err
		}
		u, err := s.Users.ByID(ctx, t.UserID)
		if err != nil {
			return err
		}
		u.PasswordHash = hash
		if !u.EmailVerified() {
			u.EmailVerifiedAt = &now
		}
		if err := s.Users.Update(ctx, u); err != nil {
			return err
		}
		if err := s.Tokens.RevokeAllForUser(ctx, u.ID, now); err != nil {
			return err
		}
		return s.Audit.Record(ctx, u.ID, "password_reset", "user", u.ID, nil)
	})
}

// ---------- verificação em duas etapas (TOTP) ----------

type MFASetup struct {
	Secret string
	URI    string
}

// SetupMFA gera um segredo pendente (ainda não ativo). Exige a senha: um token de
// acesso roubado não basta para prender a conta em um autenticador do atacante.
func (s *Service) SetupMFA(ctx context.Context, actor shared.Actor, password string) (*MFASetup, error) {
	var out *MFASetup
	err := s.Tx.WithinTx(ctx, func(ctx context.Context) error {
		u, err := s.Users.Lock(ctx, actor.UserID)
		if err != nil {
			return err
		}
		if !s.Hasher.Compare(u.PasswordHash, password) {
			return wrongPassword("password")
		}
		if u.MFAEnabled() {
			return domain.ErrMFAAlreadyEnabled
		}
		secret, err := s.TOTP.NewSecret()
		if err != nil {
			return err
		}
		sealed, err := s.Box.Seal(secret)
		if err != nil {
			return err
		}
		u.TOTPSecret, u.TOTPLastCounter = &sealed, 0
		out = &MFASetup{Secret: secret, URI: s.TOTP.URI(secret, u.Email)}
		return s.Users.Update(ctx, u)
	})
	return out, err
}

// EnableMFA confirma o primeiro código, gera os códigos de recuperação e troca a
// sessão por uma "com segundo fator" — as demais sessões são encerradas.
func (s *Service) EnableMFA(ctx context.Context, actor shared.Actor, code, userAgent string) (*Session, []string, error) {
	var sess *Session
	var codes []string
	err := s.Tx.WithinTx(ctx, func(ctx context.Context) error {
		u, err := s.Users.Lock(ctx, actor.UserID)
		if err != nil {
			return err
		}
		if u.MFAEnabled() {
			return domain.ErrMFAAlreadyEnabled
		}
		if u.TOTPSecret == nil {
			return domain.ErrMFANotStarted
		}
		if err := s.checkTOTP(u, code); err != nil {
			return err
		}
		now := s.Now()
		u.TOTPEnabledAt = &now
		if err := s.Users.Update(ctx, u); err != nil {
			return err
		}
		if codes, err = s.newRecoveryCodes(ctx, u.ID); err != nil {
			return err
		}
		if err := s.Tokens.RevokeAllForUser(ctx, u.ID, now); err != nil {
			return err
		}
		if sess, err = s.newSession(ctx, u, uuid.New(), userAgent, true); err != nil {
			return err
		}
		return s.Audit.Record(ctx, u.ID, "mfa_enabled", "user", u.ID, nil)
	})
	return sess, codes, err
}

// DisableMFA exige senha e um código (do app ou de recuperação).
func (s *Service) DisableMFA(ctx context.Context, actor shared.Actor, password, code string) error {
	return s.Tx.WithinTx(ctx, func(ctx context.Context) error {
		u, err := s.Users.Lock(ctx, actor.UserID)
		if err != nil {
			return err
		}
		if !s.Hasher.Compare(u.PasswordHash, password) {
			return wrongPassword("password")
		}
		if !u.MFAEnabled() {
			return domain.ErrMFANotEnabled
		}
		if err := s.checkSecondFactor(ctx, u, code); err != nil {
			return err
		}
		u.TOTPSecret, u.TOTPEnabledAt, u.TOTPLastCounter = nil, nil, 0
		if err := s.Users.Update(ctx, u); err != nil {
			return err
		}
		if err := s.UserTokens.Invalidate(ctx, u.ID, domain.PurposeMFARecovery, s.Now()); err != nil {
			return err
		}
		return s.Audit.Record(ctx, u.ID, "mfa_disabled", "user", u.ID, nil)
	})
}

// RegenerateRecoveryCodes invalida os códigos antigos e devolve 10 novos.
func (s *Service) RegenerateRecoveryCodes(ctx context.Context, actor shared.Actor, code string) ([]string, error) {
	var codes []string
	err := s.Tx.WithinTx(ctx, func(ctx context.Context) error {
		u, err := s.Users.Lock(ctx, actor.UserID)
		if err != nil {
			return err
		}
		if !u.MFAEnabled() {
			return domain.ErrMFANotEnabled
		}
		if err := s.checkTOTP(u, code); err != nil {
			return err
		}
		if err := s.Users.Update(ctx, u); err != nil { // grava o contador do código usado
			return err
		}
		codes, err = s.newRecoveryCodes(ctx, u.ID)
		return err
	})
	return codes, err
}

// CompleteMFA é a segunda etapa do login: troca o desafio + código por uma sessão.
func (s *Service) CompleteMFA(ctx context.Context, challenge, code, userAgent string) (*Session, error) {
	var sess *Session
	err := s.Tx.WithinTx(ctx, func(ctx context.Context) error {
		now := s.Now()
		t, err := s.UserTokens.Find(ctx, domain.PurposeMFALogin, s.RefreshGen.Hash(challenge), now)
		if err != nil {
			return domain.ErrMFAChallenge
		}
		u, err := s.Users.Lock(ctx, t.UserID)
		if err != nil || u.Status != domain.StatusActive || !u.MFAEnabled() {
			return domain.ErrMFAChallenge
		}
		if err := s.checkSecondFactor(ctx, u, code); err != nil {
			return err
		}
		// Consumir por último: um código errado não queima o desafio (o limite de
		// tentativas vem do rate limit e da validade de 5 minutos).
		if _, err := s.UserTokens.Consume(ctx, domain.PurposeMFALogin, t.TokenHash, now); err != nil {
			return domain.ErrMFAChallenge
		}
		u.LastLoginAt = &now
		if err := s.Users.Update(ctx, u); err != nil {
			return err
		}
		sess, err = s.newSession(ctx, u, uuid.New(), userAgent, true)
		return err
	})
	if err != nil {
		return nil, err
	}
	return sess, nil
}

// checkSecondFactor aceita código do app (6 dígitos) ou de recuperação (XXXX-XXXX).
func (s *Service) checkSecondFactor(ctx context.Context, u *domain.User, code string) error {
	if digits := strings.ReplaceAll(strings.TrimSpace(code), " ", ""); len(digits) == 6 {
		return s.checkTOTP(u, digits)
	}
	normalized := s.TOTP.NormalizeRecoveryCode(code)
	if _, err := s.UserTokens.ConsumeForUser(ctx, u.ID, domain.PurposeMFARecovery,
		s.RefreshGen.Hash(normalized), s.Now()); err != nil {
		return domain.ErrMFAInvalid
	}
	return s.Audit.Record(ctx, u.ID, "mfa_recovery_code_used", "user", u.ID, nil)
}

// checkTOTP valida o código e avança o contador (o chamador persiste o usuário).
func (s *Service) checkTOTP(u *domain.User, code string) error {
	if u.TOTPSecret == nil {
		return domain.ErrMFAInvalid
	}
	secret, err := s.Box.Open(*u.TOTPSecret)
	if err != nil {
		return err
	}
	counter, ok := s.TOTP.Verify(secret, code, s.Now(), u.TOTPLastCounter)
	if !ok {
		return domain.ErrMFAInvalid
	}
	u.TOTPLastCounter = counter
	return nil
}

func (s *Service) newRecoveryCodes(ctx context.Context, userID uuid.UUID) ([]string, error) {
	now := s.Now()
	if err := s.UserTokens.Invalidate(ctx, userID, domain.PurposeMFARecovery, now); err != nil {
		return nil, err
	}
	codes := make([]string, 0, recoveryCodes)
	for range recoveryCodes {
		c, err := s.TOTP.NewRecoveryCode()
		if err != nil {
			return nil, err
		}
		if err := s.UserTokens.Create(ctx, &domain.UserToken{ID: uuid.New(), UserID: userID,
			Purpose: domain.PurposeMFARecovery, TokenHash: s.RefreshGen.Hash(c), ExpiresAt: now.Add(recoveryValidity),
			CreatedAt: now}); err != nil {
			return nil, err
		}
		codes = append(codes, c)
	}
	return codes, nil
}

func wrongPassword(field string) error {
	return shared.NewValidation("VALIDATION_ERROR", "Dados inválidos.",
		shared.FieldError{Field: field, Message: "senha incorreta"})
}

// ---------- foto de perfil ----------

// SetPhoto troca a foto do freelancer pelo arquivo enviado (a antiga é apagada).
func (s *Service) SetPhoto(ctx context.Context, actor shared.Actor, r io.Reader) (*Me, error) {
	if actor.Role != string(domain.RoleFreelancer) {
		return nil, shared.NewForbidden("FORBIDDEN", "Só freelancers têm foto de perfil.")
	}
	url, err := s.Photos.SaveAvatar(ctx, r)
	if err != nil {
		return nil, err
	}
	old, err := s.replacePhoto(ctx, actor.UserID, url)
	if err != nil {
		s.Photos.Delete(url)
		return nil, err
	}
	if old != "" && s.Photos.Owns(old) {
		s.Photos.Delete(old)
	}
	return s.Me(ctx, actor)
}

func (s *Service) RemovePhoto(ctx context.Context, actor shared.Actor) (*Me, error) {
	old, err := s.replacePhoto(ctx, actor.UserID, "")
	if err != nil {
		return nil, err
	}
	if old != "" && s.Photos.Owns(old) {
		s.Photos.Delete(old)
	}
	return s.Me(ctx, actor)
}

func (s *Service) replacePhoto(ctx context.Context, userID uuid.UUID, url string) (old string, err error) {
	err = s.Tx.WithinTx(ctx, func(ctx context.Context) error {
		p, err := s.Profiles.Freelancer(ctx, userID)
		if err != nil {
			return err
		}
		old = text.Val(p.PhotoURL)
		p.PhotoURL = text.Ptr(url)
		return s.Profiles.SaveFreelancer(ctx, p)
	})
	return old, err
}

// send dispara o e-mail fora da requisição: falha de SMTP não pode derrubar o
// cadastro nem atrasar a resposta. Erros vão para o log.
func (s *Service) send(ctx context.Context, e Email) {
	job := func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		defer cancel()
		if err := s.Mailer.Send(ctx, e); err != nil && s.Log != nil {
			s.Log.WarnContext(ctx, "falha ao enviar e-mail", "subject", e.Subject, "error", err)
		}
	}
	if s.SyncMail {
		job()
		return
	}
	go job()
}
