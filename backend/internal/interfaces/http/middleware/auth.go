package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/will-ferr/Freela-Eventos/backend/internal/domain/shared"
	"github.com/will-ferr/Freela-Eventos/backend/internal/interfaces/http/response"
)

const actorKey = "actor"

type TokenParser interface {
	Parse(raw string) (uuid.UUID, string, error)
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
		id, role, err := p.Parse(raw)
		if err != nil {
			// O frontend usa este código para tentar o refresh automaticamente.
			response.AbortWith(c, http.StatusUnauthorized, "TOKEN_EXPIRED", "Sessão expirada.")
			return
		}
		c.Set(actorKey, shared.Actor{UserID: id, Role: role})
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
