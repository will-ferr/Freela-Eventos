// Package security implementa hash de senha (bcrypt), tokens de acesso (JWT HS256)
// e refresh tokens opacos.
package security

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"github.com/will-ferr/Freela-Eventos/backend/internal/domain/shared"
)

const bcryptCost = 12

type PasswordHasher struct{ cost int }

func NewPasswordHasher() *PasswordHasher { return &PasswordHasher{cost: bcryptCost} }

// NewTestHasher usa custo mínimo para os testes rodarem rápido.
func NewTestHasher() *PasswordHasher { return &PasswordHasher{cost: bcrypt.MinCost} }

func (h *PasswordHasher) Hash(pw string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(pw), h.cost)
	return string(b), err
}

func (h *PasswordHasher) Compare(hash, pw string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(pw)) == nil
}

// dummyHash: comparar mesmo quando o e-mail não existe evita revelar, pelo tempo
// de resposta, quais e-mails estão cadastrados.
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("workevent-dummy-password"), bcryptCost)

func (h *PasswordHasher) CompareDummy(pw string) {
	_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(pw))
}

type Claims struct {
	Role          string `json:"role"`
	EmailVerified bool   `json:"ev,omitempty"`
	MFA           bool   `json:"mfa,omitempty"`
	jwt.RegisteredClaims
}

// AccessClaims é o que vai no access token além do sujeito.
type AccessClaims struct {
	UserID        uuid.UUID
	Role          string
	EmailVerified bool
	MFA           bool
}

type TokenIssuer struct {
	secret    []byte
	accessTTL time.Duration
	issuer    string
}

const (
	audienceAPI     = "api"
	audienceStream  = "stream" // ticket curto para o EventSource (que não envia headers)
	streamTicketTTL = time.Minute
)

func NewTokenIssuer(secret string, accessTTL time.Duration) *TokenIssuer {
	return &TokenIssuer{secret: []byte(secret), accessTTL: accessTTL, issuer: "workevent"}
}

func (t *TokenIssuer) AccessTTL() time.Duration { return t.accessTTL }

func (t *TokenIssuer) Issue(a shared.Actor, now time.Time) (string, error) {
	return t.sign(AccessClaims{UserID: a.UserID, Role: a.Role, EmailVerified: a.EmailVerified, MFA: a.MFA},
		audienceAPI, now, t.accessTTL)
}

// IssueStreamTicket gera um token de 1 minuto que só serve para abrir o stream de notificações.
func (t *TokenIssuer) IssueStreamTicket(a shared.Actor, now time.Time) (string, error) {
	return t.sign(AccessClaims{UserID: a.UserID, Role: a.Role, EmailVerified: a.EmailVerified, MFA: a.MFA},
		audienceStream, now, streamTicketTTL)
}

func (t *TokenIssuer) sign(a AccessClaims, audience string, now time.Time, ttl time.Duration) (string, error) {
	claims := Claims{
		Role: a.Role, EmailVerified: a.EmailVerified, MFA: a.MFA,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   a.UserID.String(),
			Issuer:    t.issuer,
			Audience:  jwt.ClaimStrings{audience},
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
			ID:        uuid.NewString(),
		},
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(t.secret)
}

var ErrInvalidToken = errors.New("token inválido")

// Parse valida um access token e devolve o ator.
func (t *TokenIssuer) Parse(raw string) (shared.Actor, error) { return t.parse(raw, audienceAPI) }

// ParseStreamTicket valida um ticket de stream (não aceita access tokens e vice-versa).
func (t *TokenIssuer) ParseStreamTicket(raw string) (shared.Actor, error) {
	return t.parse(raw, audienceStream)
}

func (t *TokenIssuer) parse(raw, audience string) (shared.Actor, error) {
	var c Claims
	tok, err := jwt.ParseWithClaims(raw, &c, func(tk *jwt.Token) (any, error) {
		// Fixar o algoritmo impede o ataque de trocar HS256 por "none" ou RS256.
		if tk.Method != jwt.SigningMethodHS256 {
			return nil, fmt.Errorf("algoritmo inesperado %v", tk.Header["alg"])
		}
		return t.secret, nil
	}, jwt.WithIssuer(t.issuer), jwt.WithAudience(audience), jwt.WithExpirationRequired())
	if err != nil || !tok.Valid {
		return shared.Actor{}, ErrInvalidToken
	}
	id, err := uuid.Parse(c.Subject)
	if err != nil {
		return shared.Actor{}, ErrInvalidToken
	}
	return shared.Actor{UserID: id, Role: c.Role, EmailVerified: c.EmailVerified, MFA: c.MFA}, nil
}

// NewRefreshToken devolve o valor enviado ao cliente e o hash que vai para o banco.
func NewRefreshToken() (raw, hash string, err error) {
	b := make([]byte, 32)
	if _, err = rand.Read(b); err != nil {
		return "", "", err
	}
	raw = base64.RawURLEncoding.EncodeToString(b)
	return raw, HashToken(raw), nil
}

func HashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// RefreshTokens adapta as funções acima à porta usada pela camada de aplicação.
type RefreshTokens struct{}

func (RefreshTokens) New() (string, string, error) { return NewRefreshToken() }
func (RefreshTokens) Hash(raw string) string       { return HashToken(raw) }
