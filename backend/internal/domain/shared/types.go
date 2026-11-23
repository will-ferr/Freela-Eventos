package shared

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Page descreve paginação por offset; Limit é sempre limitado em Normalize.
type Page struct {
	Limit  int
	Offset int
}

func (p Page) Normalize() Page {
	if p.Limit <= 0 || p.Limit > 100 {
		p.Limit = 20
	}
	if p.Offset < 0 {
		p.Offset = 0
	}
	return p
}

// Transactor executa fn numa transação; repositórios usados dentro de fn com o
// ctx recebido participam dela. Mantém o domínio sem dependência de GORM.
type Transactor interface {
	WithinTx(ctx context.Context, fn func(ctx context.Context) error) error
}

// Clock permite controlar o "agora" nos testes de regras com prazo.
type Clock func() time.Time

func SystemClock() time.Time { return time.Now().UTC() }

// Actor é quem executa um caso de uso (vem do token de acesso).
type Actor struct {
	UserID        uuid.UUID
	Role          string
	EmailVerified bool
	MFA           bool // sessão autenticada com segundo fator
}

func (a Actor) IsAdmin() bool { return a.Role == "admin" }

var states = map[string]bool{
	"AC": true, "AL": true, "AP": true, "AM": true, "BA": true, "CE": true, "DF": true, "ES": true, "GO": true,
	"MA": true, "MT": true, "MS": true, "MG": true, "PA": true, "PB": true, "PR": true, "PE": true, "PI": true,
	"RJ": true, "RN": true, "RS": true, "RO": true, "RR": true, "SC": true, "SP": true, "SE": true, "TO": true,
}

// ValidState valida a sigla de uma UF brasileira (case-insensitive).
func ValidState(s string) bool { return states[strings.ToUpper(s)] }
