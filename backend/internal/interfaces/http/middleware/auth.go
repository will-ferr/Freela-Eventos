package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/will-ferr/Freela-Eventos/backend/internal/domain/identity"
	"github.com/will-ferr/Freela-Eventos/backend/internal/domain/shared"
	"github.com/will-ferr/Freela-Eventos/backend/internal/interfaces/http/response"
)

const actorKey = "actor"

type TokenParser interface {
	Parse(raw string) (shared.Actor, error)
}

// RequireAuth valida o access token (Authorization: Bearer) e coloca o ator no contexto.
func RequireAuth(p TokenParser) gin.HandlerFunc {
	return func(c *gin.Context) {
		h := c.GetHeader("Authorization")
		raw, ok := strings.CutPrefix(h, "Bearer ")
		if !ok || raw == "" {
			response.AbortWith(c, http.StatusUnauthorized, "NOT_AUTHENTICATED", "Faça login para continuar.")
			return
		}
		actor, err := p.Parse(raw)
		if err != nil {
			// O frontend usa este código para tentar o refresh automaticamente.
			response.AbortWith(c, http.StatusUnauthorized, "TOKEN_EXPIRED", "Sessão expirada.")
			return
		}
		c.Set(actorKey, actor)
		c.Next()
	}
}

// RequireVerifiedEmail bloqueia ações que expõem a conta a terceiros (publicar
// vagas, candidatar-se) até o e-mail ser confirmado.
func RequireVerifiedEmail() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !Actor(c).EmailVerified {
			response.Abort(c, identity.ErrEmailNotVerified)
			return
		}
		c.Next()
	}
}

// RequireMFA exige sessão aberta com segundo fator (usado na área administrativa
// quando MFA_REQUIRED_ADMIN=true).
func RequireMFA(enabled bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		if enabled && !Actor(c).MFA {
			response.Abort(c, identity.ErrMFARequired)
			return
		}
		c.Next()
	}
}

// RequireRole implementa o RBAC: só os papéis listados passam.
func RequireRole(roles ...string) gin.HandlerFunc {
	allowed := make(map[string]bool, len(roles))
	for _, r := range roles {
		allowed[r] = true
	}
	return func(c *gin.Context) {
		if !allowed[Actor(c).Role] {
			response.AbortWith(c, http.StatusForbidden, "FORBIDDEN", "Seu perfil não tem acesso a este recurso.")
			return
		}
		c.Next()
	}
}

func Actor(c *gin.Context) shared.Actor {
	a, _ := c.Get(actorKey)
	actor, _ := a.(shared.Actor)
	return actor
}
