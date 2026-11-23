package handler

import (
	"errors"
	"net/http"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"

	"github.com/will-ferr/Freela-Eventos/backend/internal/domain/shared"
	"github.com/will-ferr/Freela-Eventos/backend/internal/interfaces/http/response"
)

func init() {
	// Mensagens de validação usam o nome JSON do campo, não o nome Go.
	if v, ok := binding.Validator.Engine().(*validator.Validate); ok {
		v.RegisterTagNameFunc(func(f reflect.StructField) string {
			name := strings.SplitN(f.Tag.Get("json"), ",", 2)[0]
			if name == "-" {
				return ""
			}
			return name
		})
	}
}

var validationMessages = map[string]string{
	"required": "campo obrigatório",
	"email":    "e-mail inválido",
	"min":      "valor abaixo do mínimo",
	"max":      "valor acima do máximo",
	"oneof":    "valor não permitido",
	"uuid":     "identificador inválido",
	"gte":      "valor abaixo do mínimo",
	"lte":      "valor acima do máximo",
}

// bind decodifica o JSON e transforma erros de validação em 422 com os campos.
func bind(c *gin.Context, dst any) bool {
	if err := c.ShouldBindJSON(dst); err != nil {
		var ve validator.ValidationErrors
		if errors.As(err, &ve) {
			fields := make([]shared.FieldError, 0, len(ve))
			for _, fe := range ve {
				msg := validationMessages[fe.Tag()]
				if msg == "" {
					msg = "valor inválido"
				}
				fields = append(fields, shared.FieldError{Field: fe.Field(), Message: msg})
			}
			response.Abort(c, shared.NewValidation("VALIDATION_ERROR", "Dados inválidos.", fields...))
			return false
		}
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			response.AbortWith(c, http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", "Corpo da requisição muito grande.")
			return false
		}
		response.Abort(c, shared.NewValidation("INVALID_JSON", "Corpo da requisição inválido."))
		return false
	}
	return true
}

// paramID lê o :id da rota como UUID (404 se inválido).
func paramID(c *gin.Context) (uuid.UUID, bool) {
	const name = "id"
	id, err := uuid.Parse(c.Param(name))
	if err != nil {
		response.AbortWith(c, http.StatusNotFound, "NOT_FOUND", "Recurso não encontrado.")
		return uuid.Nil, false
	}
	return id, true
}

func queryUUID(c *gin.Context, name string) *uuid.UUID {
	if v := c.Query(name); v != "" {
		if id, err := uuid.Parse(v); err == nil {
			return &id
		}
	}
	return nil
}

func queryTime(c *gin.Context, name string) *time.Time {
	v := c.Query(name)
	if v == "" {
		return nil
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02"} {
		if t, err := time.Parse(layout, v); err == nil {
			return &t
		}
	}
	return nil
}

func page(c *gin.Context) shared.Page {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	offset, _ := strconv.Atoi(c.DefaultQuery("offset", "0"))
	return shared.Page{Limit: limit, Offset: offset}.Normalize()
}

// Paged é o envelope de listas paginadas.
type Paged[T any] struct {
	Items  []T   `json:"items"`
	Total  int64 `json:"total"`
	Limit  int   `json:"limit"`
	Offset int   `json:"offset"`
}

func paged[T any](items []T, total int64, p shared.Page) Paged[T] {
	if items == nil {
		items = []T{}
	}
	return Paged[T]{Items: items, Total: total, Limit: p.Limit, Offset: p.Offset}
}

func mapSlice[A, B any](in []A, f func(A) B) []B {
	out := make([]B, len(in))
	for i, v := range in {
		out[i] = f(v)
	}
	return out
}

func fail(c *gin.Context, err error) { response.Abort(c, err) }

func invalidField(field, msg string) error {
	return shared.NewValidation("VALIDATION_ERROR", "Dados inválidos.", shared.FieldError{Field: field, Message: msg})
}
