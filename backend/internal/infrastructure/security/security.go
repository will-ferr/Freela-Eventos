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
	Role string `json:"role"`
	jwt.RegisteredClaims
}

type TokenIssuer struct {
	secret    []byte
	accessTTL time.Duration
	issuer    string
}

func NewTokenIssuer(secret string, accessTTL time.Duration) *TokenIssuer {
	return &TokenIssuer{secret: []byte(secret), accessTTL: accessTTL, issuer: "workevent"}
}

func (t *TokenIssuer) AccessTTL() time.Duration { return t.accessTTL }

func (t *TokenIssuer) Issue(userID uuid.UUID, role string, now time.Time) (string, error) {
	claims := Claims{
		Role: role,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   userID.String(),
			Issuer:    t.issuer,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(t.accessTTL)),
			ID:        uuid.NewString(),
		},
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(t.secret)
}

var ErrInvalidToken = errors.New("token inválido")

func (t *TokenIssuer) Parse(raw string) (uuid.UUID, string, error) {
	var c Claims
	tok, err := jwt.ParseWithClaims(raw, &c, func(tk *jwt.Token) (any, error) {
		// Fixar o algoritmo impede o ataque de trocar HS256 por "none" ou RS256.
		if tk.Method != jwt.SigningMethodHS256 {
			return nil, fmt.Errorf("algoritmo inesperado %v", tk.Header["alg"])
		}
		return t.secret, nil
	}, jwt.WithIssuer(t.issuer), jwt.WithExpirationRequired())
	if err != nil || !tok.Valid {
		return uuid.Nil, "", ErrInvalidToken
	}
	id, err := uuid.Parse(c.Subject)
	if err != nil {
		return uuid.Nil, "", ErrInvalidToken
	}
	return id, c.Role, nil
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
