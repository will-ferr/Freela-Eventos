package handler

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	appid "github.com/will-ferr/Freela-Eventos/backend/internal/application/identity"
	"github.com/will-ferr/Freela-Eventos/backend/internal/domain/identity"
	"github.com/will-ferr/Freela-Eventos/backend/internal/domain/text"
	"github.com/will-ferr/Freela-Eventos/backend/internal/interfaces/http/middleware"
)

const refreshCookie = "we_refresh"
const refreshPath = "/api/v1/auth"

// sessionHintCookie diz ao frontend que existe uma sessão para renovar. Não tem
// segredo (o valor é "1") e serve só para evitar um POST /auth/refresh — e um 401
// no console — a cada visita de quem não está logado.
const sessionHintCookie = "we_session"

type AuthHandler struct {
	svc          *appid.Service
	cookieSecure bool
}

func NewAuthHandler(svc *appid.Service, cookieSecure bool) *AuthHandler {
	return &AuthHandler{svc: svc, cookieSecure: cookieSecure}
}

type UserDTO struct {
	ID            uuid.UUID  `json:"id"`
	Email         string     `json:"email"`
	Name          string     `json:"name"`
	Phone         string     `json:"phone,omitempty"`
	Role          string     `json:"role"`
	Status        string     `json:"status"`
	EmailVerified bool       `json:"email_verified"`
	MFAEnabled    bool       `json:"mfa_enabled"`
	LastLoginAt   *time.Time `json:"last_login_at,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
}

func userDTO(u identity.User) UserDTO {
	return UserDTO{ID: u.ID, Email: u.Email, Name: u.Name, Phone: text.Val(u.Phone), Role: string(u.Role),
		Status: u.Status, EmailVerified: u.EmailVerified(), MFAEnabled: u.MFAEnabled(), LastLoginAt: u.LastLoginAt,
		CreatedAt: u.CreatedAt}
}

type SessionDTO struct {
	AccessToken string  `json:"access_token"`
	TokenType   string  `json:"token_type" example:"Bearer"`
	ExpiresIn   int     `json:"expires_in" example:"900"`
	User        UserDTO `json:"user"`
}

// setSession devolve o access token no corpo e o refresh token em cookie httpOnly (ADR-0003).
func (h *AuthHandler) setSession(c *gin.Context, s *appid.Session, status int) {
	h.writeCookie(c, s)
	c.JSON(status, sessionDTO(s))
}

func (h *AuthHandler) writeCookie(c *gin.Context, s *appid.Session) {
	c.SetSameSite(http.SameSiteStrictMode)
	maxAge := int(time.Until(s.RefreshExpires).Seconds())
	c.SetCookie(refreshCookie, s.RefreshToken, maxAge, refreshPath, "", h.cookieSecure, true)
	c.SetCookie(sessionHintCookie, "1", maxAge, "/", "", h.cookieSecure, false)
	c.Header("Cache-Control", "no-store")
}

func sessionDTO(s *appid.Session) SessionDTO {
	return SessionDTO{AccessToken: s.AccessToken, TokenType: "Bearer", ExpiresIn: s.ExpiresIn, User: userDTO(s.User)}
}

func (h *AuthHandler) clearCookie(c *gin.Context) {
	c.SetSameSite(http.SameSiteStrictMode)
	c.SetCookie(refreshCookie, "", -1, refreshPath, "", h.cookieSecure, true)
	c.SetCookie(sessionHintCookie, "", -1, "/", "", h.cookieSecure, false)
}

type RegisterRequest struct {
	Name     string `json:"name" binding:"required,min=2,max=120"`
	Email    string `json:"email" binding:"required,email,max=254"`
	Password string `json:"password" binding:"required,min=8,max=72"`
	Phone    string `json:"phone" binding:"max=30"`
	Role     string `json:"role" binding:"required,oneof=freelancer contractor"`
}

// Register godoc
//
//	@Summary	Cadastro de freelancer ou contratante
//	@Tags		auth
//	@Accept		json
//	@Produce	json
//	@Param		body	body		RegisterRequest	true	"dados"
//	@Success	201		{object}	SessionDTO
//	@Failure	409		{object}	response.ErrorBody
//	@Failure	422		{object}	response.ErrorBody
//	@Router		/auth/register [post]
func (h *AuthHandler) Register(c *gin.Context) {
	var req RegisterRequest
	if !bind(c, &req) {
		return
	}
	s, err := h.svc.Register(c.Request.Context(), appid.RegisterInput{Name: req.Name, Email: req.Email,
		Password: req.Password, Phone: req.Phone, Role: req.Role}, c.Request.UserAgent())
	if err != nil {
		fail(c, err)
		return
	}
	h.setSession(c, s, http.StatusCreated)
}

// MFAChallengeDTO é a resposta do login quando a conta usa verificação em duas etapas.
type MFAChallengeDTO struct {
	MFARequired bool   `json:"mfa_required" example:"true"`
	MFAToken    string `json:"mfa_token"`
}

type LoginRequest struct {
	Email    string `json:"email" binding:"required,max=254"`
	Password string `json:"password" binding:"required,max=72"`
}

// Login godoc
//
//	@Summary		Login
//	@Description	Com verificação em duas etapas ativa, devolve MFAChallengeDTO; complete em /auth/mfa.
//	@Tags			auth
//	@Accept			json
//	@Produce		json
//	@Param			body	body		LoginRequest	true	"credenciais"
//	@Success		200		{object}	SessionDTO
//	@Failure		401		{object}	response.ErrorBody
//	@Router			/auth/login [post]
func (h *AuthHandler) Login(c *gin.Context) {
	var req LoginRequest
	if !bind(c, &req) {
		return
	}
	r, err := h.svc.Login(c.Request.Context(), req.Email, req.Password, c.Request.UserAgent())
	if err != nil {
		fail(c, err)
		return
	}
	if r.MFAChallenge != "" {
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, MFAChallengeDTO{MFARequired: true, MFAToken: r.MFAChallenge})
		return
	}
	h.setSession(c, r.Session, http.StatusOK)
}

// Refresh godoc
//
//	@Summary		Renova o access token
//	@Description	Usa o cookie httpOnly de refresh; devolve novo access token e rotaciona o cookie.
//	@Tags			auth
//	@Produce		json
//	@Success		200	{object}	SessionDTO
//	@Failure		401	{object}	response.ErrorBody
//	@Router			/auth/refresh [post]
func (h *AuthHandler) Refresh(c *gin.Context) {
	raw, _ := c.Cookie(refreshCookie)
	s, err := h.svc.Refresh(c.Request.Context(), raw, c.Request.UserAgent())
	if err != nil {
		h.clearCookie(c)
		fail(c, err)
		return
	}
	h.setSession(c, s, http.StatusOK)
}

// Logout godoc
//
//	@Summary	Encerra a sessão
//	@Tags		auth
//	@Success	204
//	@Router		/auth/logout [post]
func (h *AuthHandler) Logout(c *gin.Context) {
	raw, _ := c.Cookie(refreshCookie)
	if err := h.svc.Logout(c.Request.Context(), raw); err != nil {
		fail(c, err)
		return
	}
	h.clearCookie(c)
	c.Status(http.StatusNoContent)
}

type MeDTO struct {
	User              UserDTO        `json:"user"`
	Freelancer        *FreelancerDTO `json:"freelancer,omitempty"`
	Contractor        *ContractorDTO `json:"contractor,omitempty"`
	RecoveryCodesLeft int64          `json:"recovery_codes_left"`
}

type FreelancerDTO struct {
	Bio         string  `json:"bio"`
	City        string  `json:"city"`
	State       string  `json:"state"`
	PhotoURL    string  `json:"photo_url"`
	RatingAvg   float64 `json:"rating_avg"`
	RatingCount int     `json:"rating_count"`
}

type ContractorDTO struct {
	CompanyName string  `json:"company_name"`
	Document    string  `json:"document"`
	City        string  `json:"city"`
	State       string  `json:"state"`
	RatingAvg   float64 `json:"rating_avg"`
	RatingCount int     `json:"rating_count"`
}

func freelancerDTO(p *identity.FreelancerProfile) *FreelancerDTO {
	if p == nil {
		return nil
	}
	return &FreelancerDTO{Bio: text.Val(p.Bio), City: text.Val(p.City), State: text.Val(p.State),
		PhotoURL: text.Val(p.PhotoURL), RatingAvg: p.RatingAvg, RatingCount: p.RatingCount}
}

func meDTO(m *appid.Me) MeDTO {
	out := MeDTO{User: userDTO(m.User), Freelancer: freelancerDTO(m.Freelancer), RecoveryCodesLeft: m.RecoveryCodesLeft}
	if p := m.Contractor; p != nil {
		out.Contractor = &ContractorDTO{CompanyName: text.Val(p.CompanyName), Document: text.Val(p.Document),
			City: text.Val(p.City), State: text.Val(p.State), RatingAvg: p.RatingAvg, RatingCount: p.RatingCount}
	}
	return out
}

// Me godoc
//
//	@Summary	Dados da conta logada
//	@Tags		conta
//	@Security	BearerAuth
//	@Produce	json
//	@Success	200	{object}	MeDTO
//	@Router		/me [get]
func (h *AuthHandler) Me(c *gin.Context) {
	m, err := h.svc.Me(c.Request.Context(), middleware.Actor(c))
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, meDTO(m))
}

type AccountRequest struct {
	Name        string `json:"name" binding:"required,min=2,max=120"`
	Phone       string `json:"phone" binding:"max=30"`
	Bio         string `json:"bio" binding:"max=2000"`
	City        string `json:"city" binding:"max=120"`
	State       string `json:"state" binding:"max=2"`
	PhotoURL    string `json:"photo_url" binding:"max=500"`
	CompanyName string `json:"company_name" binding:"max=160"`
	Document    string `json:"document" binding:"max=20"`
}

// UpdateMe godoc
//
//	@Summary	Atualiza conta e perfil
//	@Tags		conta
//	@Security	BearerAuth
//	@Accept		json
//	@Produce	json
//	@Param		body	body		AccountRequest	true	"dados"
//	@Success	200		{object}	MeDTO
//	@Router		/me [put]
func (h *AuthHandler) UpdateMe(c *gin.Context) {
	var req AccountRequest
	if !bind(c, &req) {
		return
	}
	m, err := h.svc.UpdateAccount(c.Request.Context(), middleware.Actor(c), appid.AccountInput{Name: req.Name,
		Phone: req.Phone, Bio: req.Bio, City: req.City, State: req.State, PhotoURL: req.PhotoURL,
		CompanyName: req.CompanyName, Document: req.Document})
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, meDTO(m))
}

type PasswordRequest struct {
	CurrentPassword string `json:"current_password" binding:"required,max=72"`
	NewPassword     string `json:"new_password" binding:"required,min=8,max=72"`
}

// ChangePassword godoc
//
//	@Summary	Troca a senha (encerra as outras sessões)
//	@Tags		conta
//	@Security	BearerAuth
//	@Accept		json
//	@Param		body	body	PasswordRequest	true	"senhas"
//	@Success	204
//	@Router		/me/password [post]
func (h *AuthHandler) ChangePassword(c *gin.Context) {
	var req PasswordRequest
	if !bind(c, &req) {
		return
	}
	if err := h.svc.ChangePassword(c.Request.Context(), middleware.Actor(c), req.CurrentPassword, req.NewPassword); err != nil {
		fail(c, err)
		return
	}
	h.clearCookie(c)
	c.Status(http.StatusNoContent)
}
