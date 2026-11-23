package handler

import (
	"errors"
	"net/http"
	"os"

	"github.com/gin-gonic/gin"

	"github.com/will-ferr/Freela-Eventos/backend/internal/domain/shared"
	"github.com/will-ferr/Freela-Eventos/backend/internal/interfaces/http/middleware"
	"github.com/will-ferr/Freela-Eventos/backend/internal/interfaces/http/response"
)

// ---------- verificação de e-mail e senha ----------

type TokenRequest struct {
	Token string `json:"token" binding:"required,max=200"`
}

// VerifyEmail godoc
//
//	@Summary	Confirma o e-mail pelo token do link
//	@Tags		auth
//	@Param		body	body	TokenRequest	true	"token do e-mail"
//	@Success	204
//	@Failure	422	{object}	response.ErrorBody
//	@Router		/auth/verify-email [post]
func (h *AuthHandler) VerifyEmail(c *gin.Context) {
	var req TokenRequest
	if !bind(c, &req) {
		return
	}
	if err := h.svc.VerifyEmail(c.Request.Context(), req.Token); err != nil {
		fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// ResendVerification godoc
//
//	@Summary	Reenvia o e-mail de confirmação (1 por minuto)
//	@Tags		conta
//	@Security	BearerAuth
//	@Success	204
//	@Router		/me/verify-email/resend [post]
func (h *AuthHandler) ResendVerification(c *gin.Context) {
	if err := h.svc.ResendVerification(c.Request.Context(), middleware.Actor(c)); err != nil {
		fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

type ForgotPasswordRequest struct {
	Email string `json:"email" binding:"required,max=254"`
}

// ForgotPassword godoc
//
//	@Summary		Pede o link de redefinição de senha
//	@Description	Responde 204 sempre, exista ou não a conta (não revela e-mails cadastrados).
//	@Tags			auth
//	@Param			body	body	ForgotPasswordRequest	true	"e-mail"
//	@Success		204
//	@Router			/auth/forgot-password [post]
func (h *AuthHandler) ForgotPassword(c *gin.Context) {
	var req ForgotPasswordRequest
	if !bind(c, &req) {
		return
	}
	_ = h.svc.ForgotPassword(c.Request.Context(), req.Email)
	c.Status(http.StatusNoContent)
}

type ResetPasswordRequest struct {
	Token    string `json:"token" binding:"required,max=200"`
	Password string `json:"password" binding:"required,min=8,max=72"`
}

// ResetPassword godoc
//
//	@Summary	Define nova senha com o token do e-mail (encerra todas as sessões)
//	@Tags		auth
//	@Param		body	body	ResetPasswordRequest	true	"token e nova senha"
//	@Success	204
//	@Failure	422	{object}	response.ErrorBody
//	@Router		/auth/reset-password [post]
func (h *AuthHandler) ResetPassword(c *gin.Context) {
	var req ResetPasswordRequest
	if !bind(c, &req) {
		return
	}
	if err := h.svc.ResetPassword(c.Request.Context(), req.Token, req.Password); err != nil {
		fail(c, err)
		return
	}
	h.clearCookie(c)
	c.Status(http.StatusNoContent)
}

// ---------- verificação em duas etapas ----------

type MFALoginRequest struct {
	MFAToken string `json:"mfa_token" binding:"required,max=200"`
	Code     string `json:"code" binding:"required,max=20"`
}

// CompleteMFA godoc
//
//	@Summary	Segunda etapa do login (código do app ou de recuperação)
//	@Tags		auth
//	@Param		body	body		MFALoginRequest	true	"desafio e código"
//	@Success	200		{object}	SessionDTO
//	@Failure	401		{object}	response.ErrorBody
//	@Router		/auth/mfa [post]
func (h *AuthHandler) CompleteMFA(c *gin.Context) {
	var req MFALoginRequest
	if !bind(c, &req) {
		return
	}
	s, err := h.svc.CompleteMFA(c.Request.Context(), req.MFAToken, req.Code, c.Request.UserAgent())
	if err != nil {
		fail(c, err)
		return
	}
	h.setSession(c, s, http.StatusOK)
}

type ConfirmPasswordRequest struct {
	Password string `json:"password" binding:"required,max=72"`
}

type MFASetupDTO struct {
	Secret     string `json:"secret"`
	OTPAuthURI string `json:"otpauth_uri"`
}

// SetupMFA godoc
//
//	@Summary	Gera o segredo TOTP (QR code) — ainda não ativa
//	@Tags		conta
//	@Security	BearerAuth
//	@Param		body	body		ConfirmPasswordRequest	true	"senha atual"
//	@Success	200		{object}	MFASetupDTO
//	@Router		/me/mfa/setup [post]
func (h *AuthHandler) SetupMFA(c *gin.Context) {
	var req ConfirmPasswordRequest
	if !bind(c, &req) {
		return
	}
	s, err := h.svc.SetupMFA(c.Request.Context(), middleware.Actor(c), req.Password)
	if err != nil {
		fail(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, MFASetupDTO{Secret: s.Secret, OTPAuthURI: s.URI})
}

type CodeRequest struct {
	Code string `json:"code" binding:"required,max=20"`
}

type MFAEnabledDTO struct {
	SessionDTO
	RecoveryCodes []string `json:"recovery_codes"`
}

// EnableMFA godoc
//
//	@Summary		Ativa a verificação em duas etapas
//	@Description	Confirma o primeiro código, devolve 10 códigos de recuperação (exibidos uma única vez) e uma nova sessão; as demais sessões são encerradas.
//	@Tags			conta
//	@Security		BearerAuth
//	@Param			body	body		CodeRequest	true	"código do app"
//	@Success		200		{object}	MFAEnabledDTO
//	@Router			/me/mfa/enable [post]
func (h *AuthHandler) EnableMFA(c *gin.Context) {
	var req CodeRequest
	if !bind(c, &req) {
		return
	}
	s, codes, err := h.svc.EnableMFA(c.Request.Context(), middleware.Actor(c), req.Code, c.Request.UserAgent())
	if err != nil {
		fail(c, err)
		return
	}
	h.writeCookie(c, s)
	c.JSON(http.StatusOK, MFAEnabledDTO{SessionDTO: sessionDTO(s), RecoveryCodes: codes})
}

type DisableMFARequest struct {
	Password string `json:"password" binding:"required,max=72"`
	Code     string `json:"code" binding:"required,max=20"`
}

// DisableMFA godoc
//
//	@Summary	Desativa a verificação em duas etapas
//	@Tags		conta
//	@Security	BearerAuth
//	@Param		body	body	DisableMFARequest	true	"senha e código"
//	@Success	204
//	@Router		/me/mfa/disable [post]
func (h *AuthHandler) DisableMFA(c *gin.Context) {
	var req DisableMFARequest
	if !bind(c, &req) {
		return
	}
	if err := h.svc.DisableMFA(c.Request.Context(), middleware.Actor(c), req.Password, req.Code); err != nil {
		fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// RecoveryCodes godoc
//
//	@Summary	Gera novos códigos de recuperação (os antigos deixam de valer)
//	@Tags		conta
//	@Security	BearerAuth
//	@Param		body	body		CodeRequest	true	"código do app"
//	@Success	200		{object}	map[string][]string
//	@Router		/me/mfa/recovery-codes [post]
func (h *AuthHandler) RecoveryCodes(c *gin.Context) {
	var req CodeRequest
	if !bind(c, &req) {
		return
	}
	codes, err := h.svc.RegenerateRecoveryCodes(c.Request.Context(), middleware.Actor(c), req.Code)
	if err != nil {
		fail(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{"recovery_codes": codes})
}

// ---------- foto de perfil ----------

// MaxPhotoBytes é o limite do corpo da rota de upload (o resto da API aceita 1 MB).
const MaxPhotoBytes = 6 << 20

// UploadPhoto godoc
//
//	@Summary	Envia a foto de perfil (freelancer)
//	@Tags		conta
//	@Security	BearerAuth
//	@Accept		multipart/form-data
//	@Param		photo	formData	file	true	"JPG, PNG ou WebP até 5 MB"
//	@Success	200		{object}	MeDTO
//	@Failure	422		{object}	response.ErrorBody
//	@Router		/me/photo [put]
func (h *AuthHandler) UploadPhoto(c *gin.Context) {
	fh, err := c.FormFile("photo")
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			response.AbortWith(c, http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", "A foto deve ter até 5 MB.")
			return
		}
		fail(c, shared.NewValidation("VALIDATION_ERROR", "Dados inválidos.", shared.FieldError{Field: "photo", Message: "envie um arquivo"}))
		return
	}
	f, err := fh.Open()
	if err != nil {
		fail(c, err)
		return
	}
	defer f.Close()
	m, err := h.svc.SetPhoto(c.Request.Context(), middleware.Actor(c), f)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, meDTO(m))
}

// DeletePhoto godoc
//
//	@Summary	Remove a foto de perfil
//	@Tags		conta
//	@Security	BearerAuth
//	@Success	200	{object}	MeDTO
//	@Router		/me/photo [delete]
func (h *AuthHandler) DeletePhoto(c *gin.Context) {
	m, err := h.svc.RemovePhoto(c.Request.Context(), middleware.Actor(c))
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, meDTO(m))
}

// PhotoFiles resolve o nome do arquivo para o caminho em disco.
type PhotoFiles interface {
	Path(name string) (string, error)
}

// ServePhoto entrega as fotos públicas de perfil (nomes aleatórios, imutáveis).
func ServePhoto(files PhotoFiles) gin.HandlerFunc {
	return func(c *gin.Context) {
		path, err := files.Path(c.Param("name"))
		if err != nil {
			response.AbortWith(c, http.StatusNotFound, "NOT_FOUND", "Arquivo não encontrado.")
			return
		}
		if _, err := os.Stat(path); err != nil {
			response.AbortWith(c, http.StatusNotFound, "NOT_FOUND", "Arquivo não encontrado.")
			return
		}
		c.Header("Cache-Control", "public, max-age=31536000, immutable")
		c.Header("Content-Type", "image/jpeg")
		// A API usa CORP same-origin; fotos podem ser exibidas pelo próprio app.
		c.File(path)
	}
}
