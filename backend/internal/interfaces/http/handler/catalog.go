package handler

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	appcat "github.com/will-ferr/Freela-Eventos/backend/internal/application/catalog"
	"github.com/will-ferr/Freela-Eventos/backend/internal/domain/catalog"
	"github.com/will-ferr/Freela-Eventos/backend/internal/domain/text"
	"github.com/will-ferr/Freela-Eventos/backend/internal/interfaces/http/middleware"
)

type CatalogHandler struct{ svc *appcat.Service }

func NewCatalogHandler(svc *appcat.Service) *CatalogHandler { return &CatalogHandler{svc: svc} }

// ---------- categorias ----------

type CategoryDTO struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Slug        string    `json:"slug"`
	Description string    `json:"description"`
	IsActive    bool      `json:"is_active"`
}

func categoryDTO(c catalog.Category) CategoryDTO {
	return CategoryDTO{ID: c.ID, Name: c.Name, Slug: c.Slug, Description: text.Val(c.Description), IsActive: c.IsActive}
}

// Categories godoc
//
//	@Summary	Funções profissionais
//	@Tags		catálogo
//	@Security	BearerAuth
//	@Produce	json
//	@Success	200	{array}	CategoryDTO
//	@Router		/categories [get]
func (h *CatalogHandler) Categories(c *gin.Context) {
	items, err := h.svc.ListCategories(c.Request.Context(), middleware.Actor(c))
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, mapSlice(items, categoryDTO))
}

type CategoryRequest struct {
	Name        string `json:"name" binding:"required,min=2,max=80"`
	Description string `json:"description" binding:"max=500"`
	IsActive    *bool  `json:"is_active"`
}

// CreateCategory godoc
//
//	@Summary	Cria função profissional (admin)
//	@Tags		admin
//	@Security	BearerAuth
//	@Param		body	body		CategoryRequest	true	"dados"
//	@Success	201		{object}	CategoryDTO
//	@Router		/admin/categories [post]
func (h *CatalogHandler) CreateCategory(c *gin.Context) {
	var req CategoryRequest
	if !bind(c, &req) {
		return
	}
	cat, err := h.svc.CreateCategory(c.Request.Context(), middleware.Actor(c), appcat.CategoryInput{Name: req.Name, Description: req.Description})
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusCreated, categoryDTO(*cat))
}

// UpdateCategory godoc
//
//	@Summary	Edita ou desativa função profissional (admin)
//	@Tags		admin
//	@Security	BearerAuth
//	@Param		id		path		string			true	"id"
//	@Param		body	body		CategoryRequest	true	"dados"
//	@Success	200		{object}	CategoryDTO
//	@Router		/admin/categories/{id} [put]
func (h *CatalogHandler) UpdateCategory(c *gin.Context) {
	id, ok := paramUUID(c, "id")
	var req CategoryRequest
	if !ok || !bind(c, &req) {
		return
	}
	active := req.IsActive == nil || *req.IsActive
	cat, err := h.svc.UpdateCategory(c.Request.Context(), middleware.Actor(c), id,
		appcat.CategoryInput{Name: req.Name, Description: req.Description, IsActive: active})
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, categoryDTO(*cat))
}

// ---------- perfil profissional ----------

type SkillDTO struct {
	CategoryID      uuid.UUID `json:"category_id" binding:"required"`
	YearsExperience int       `json:"years_experience" binding:"gte=0,lte=60"`
}

type ExperienceDTO struct {
	ID          uuid.UUID `json:"id"`
	Title       string    `json:"title"`
	Company     string    `json:"company"`
	Description string    `json:"description"`
	StartDate   string    `json:"start_date"`
	EndDate     string    `json:"end_date,omitempty"`
}

type AvailabilityDTO struct {
	Weekday   int    `json:"weekday" binding:"gte=0,lte=6"`
	StartTime string `json:"start_time" binding:"required"`
	EndTime   string `json:"end_time" binding:"required"`
}

type ProfessionalDTO struct {
	Skills       []SkillDTO        `json:"skills"`
	Experiences  []ExperienceDTO   `json:"experiences"`
	Availability []AvailabilityDTO `json:"availability"`
}

func experienceDTO(e catalog.Experience) ExperienceDTO {
	d := ExperienceDTO{ID: e.ID, Title: e.Title, Company: text.Val(e.Company), Description: text.Val(e.Description),
		StartDate: e.StartDate.Format("2006-01-02")}
	if e.EndDate != nil {
		d.EndDate = e.EndDate.Format("2006-01-02")
	}
	return d
}

func professionalDTO(p *appcat.Professional) ProfessionalDTO {
	return ProfessionalDTO{
		Skills: mapSlice(p.Skills, func(s catalog.Skill) SkillDTO {
			return SkillDTO{CategoryID: s.CategoryID, YearsExperience: s.YearsExperience}
		}),
		Experiences: mapSlice(p.Experiences, experienceDTO),
		Availability: mapSlice(p.Availability, func(a catalog.Availability) AvailabilityDTO {
			return AvailabilityDTO{Weekday: a.Weekday, StartTime: a.StartTime, EndTime: a.EndTime}
		}),
	}
}

// MyProfessional godoc
//
//	@Summary	Habilidades, experiências e disponibilidade do freelancer logado
//	@Tags		freelancer
//	@Security	BearerAuth
//	@Success	200	{object}	ProfessionalDTO
//	@Router		/me/professional [get]
func (h *CatalogHandler) MyProfessional(c *gin.Context) {
	p, err := h.svc.Professional(c.Request.Context(), middleware.Actor(c).UserID)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, professionalDTO(p))
}

// SetSkills godoc
//
//	@Summary	Define as funções do freelancer
//	@Tags		freelancer
//	@Security	BearerAuth
//	@Param		body	body	[]SkillDTO	true	"funções"
//	@Success	204
//	@Router		/me/skills [put]
func (h *CatalogHandler) SetSkills(c *gin.Context) {
	var req []SkillDTO
	if !bind(c, &req) {
		return
	}
	in := mapSlice(req, func(s SkillDTO) appcat.SkillInput {
		return appcat.SkillInput{CategoryID: s.CategoryID, YearsExperience: s.YearsExperience}
	})
	if _, err := h.svc.SetSkills(c.Request.Context(), middleware.Actor(c), in); err != nil {
		fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

type ExperienceRequest struct {
	Title       string `json:"title" binding:"required,min=2,max=120"`
	Company     string `json:"company" binding:"max=120"`
	Description string `json:"description" binding:"max=1000"`
	StartDate   string `json:"start_date" binding:"required"`
	EndDate     string `json:"end_date"`
}

// AddExperience godoc
//
//	@Summary	Adiciona experiência profissional
//	@Tags		freelancer
//	@Security	BearerAuth
//	@Param		body	body		ExperienceRequest	true	"experiência"
//	@Success	201		{object}	ExperienceDTO
//	@Router		/me/experiences [post]
func (h *CatalogHandler) AddExperience(c *gin.Context) {
	var req ExperienceRequest
	if !bind(c, &req) {
		return
	}
	start, err := time.Parse("2006-01-02", req.StartDate)
	if err != nil {
		fail(c, invalidField("start_date", "use AAAA-MM-DD"))
		return
	}
	var end *time.Time
	if req.EndDate != "" {
		t, err := time.Parse("2006-01-02", req.EndDate)
		if err != nil {
			fail(c, invalidField("end_date", "use AAAA-MM-DD"))
			return
		}
		end = &t
	}
	e, err := h.svc.AddExperience(c.Request.Context(), middleware.Actor(c), appcat.ExperienceInput{Title: req.Title,
		Company: req.Company, Description: req.Description, StartDate: start, EndDate: end})
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusCreated, experienceDTO(*e))
}

// DeleteExperience godoc
//
//	@Summary	Remove experiência
//	@Tags		freelancer
//	@Security	BearerAuth
//	@Param		id	path	string	true	"id"
//	@Success	204
//	@Router		/me/experiences/{id} [delete]
func (h *CatalogHandler) DeleteExperience(c *gin.Context) {
	id, ok := paramUUID(c, "id")
	if !ok {
		return
	}
	if err := h.svc.DeleteExperience(c.Request.Context(), middleware.Actor(c), id); err != nil {
		fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// SetAvailability godoc
//
//	@Summary	Define a disponibilidade semanal
//	@Description	weekday: 0=domingo … 6=sábado. Fim antes do início = turno que vira a noite.
//	@Tags		freelancer
//	@Security	BearerAuth
//	@Param		body	body	[]AvailabilityDTO	true	"janelas"
//	@Success	204
//	@Router		/me/availability [put]
func (h *CatalogHandler) SetAvailability(c *gin.Context) {
	var req []AvailabilityDTO
	if !bind(c, &req) {
		return
	}
	items := mapSlice(req, func(a AvailabilityDTO) catalog.Availability {
		return catalog.Availability{Weekday: a.Weekday, StartTime: a.StartTime, EndTime: a.EndTime}
	})
	if _, err := h.svc.SetAvailability(c.Request.Context(), middleware.Actor(c), items); err != nil {
		fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

type FreelancerPublicDTO struct {
	ID           uuid.UUID       `json:"id"`
	Name         string          `json:"name"`
	Email        string          `json:"email,omitempty"`
	Phone        string          `json:"phone,omitempty"`
	Profile      *FreelancerDTO  `json:"profile"`
	Professional ProfessionalDTO `json:"professional"`
}

// FreelancerProfile godoc
//
//	@Summary		Perfil de um freelancer
//	@Description	E-mail e telefone só aparecem para quem tem relação de trabalho com o freelancer.
//	@Tags			catálogo
//	@Security		BearerAuth
//	@Param			id	path		string	true	"id"
//	@Success		200	{object}	FreelancerPublicDTO
//	@Router			/freelancers/{id} [get]
func (h *CatalogHandler) FreelancerProfile(c *gin.Context) {
	id, ok := paramUUID(c, "id")
	if !ok {
		return
	}
	v, err := h.svc.FreelancerProfile(c.Request.Context(), middleware.Actor(c), id)
	if err != nil {
		fail(c, err)
		return
	}
	d := FreelancerPublicDTO{ID: v.User.ID, Name: v.User.Name, Profile: freelancerDTO(&v.Profile), Professional: professionalDTO(&v.Professional)}
	if v.ShowContact {
		d.Email, d.Phone = v.User.Email, text.Val(v.User.Phone)
	}
	c.JSON(http.StatusOK, d)
}

// ---------- estabelecimentos ----------

type EstablishmentRequest struct {
	Name      string   `json:"name" binding:"required,min=2,max=120"`
	Kind      string   `json:"kind" binding:"required"`
	Phone     string   `json:"phone" binding:"max=30"`
	Street    string   `json:"street" binding:"required,max=200"`
	Number    string   `json:"number" binding:"max=20"`
	District  string   `json:"district" binding:"max=120"`
	City      string   `json:"city" binding:"required,max=120"`
	State     string   `json:"state" binding:"required,len=2"`
	ZipCode   string   `json:"zip_code" binding:"max=10"`
	Latitude  *float64 `json:"latitude"`
	Longitude *float64 `json:"longitude"`
}

type EstablishmentDTO struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	Kind      string    `json:"kind"`
	KindLabel string    `json:"kind_label"`
	Phone     string    `json:"phone"`
	Street    string    `json:"street"`
	Number    string    `json:"number"`
	District  string    `json:"district"`
	City      string    `json:"city"`
	State     string    `json:"state"`
	ZipCode   string    `json:"zip_code"`
	Latitude  *float64  `json:"latitude"`
	Longitude *float64  `json:"longitude"`
	CreatedAt time.Time `json:"created_at"`
}

func establishmentDTO(e catalog.Establishment) EstablishmentDTO {
	return EstablishmentDTO{ID: e.ID, Name: e.Name, Kind: e.Kind, KindLabel: catalog.EstablishmentKinds[e.Kind],
		Phone: text.Val(e.Phone), Street: e.Street, Number: text.Val(e.Number), District: text.Val(e.District),
		City: e.City, State: e.State, ZipCode: text.Val(e.ZipCode), Latitude: e.Latitude, Longitude: e.Longitude, CreatedAt: e.CreatedAt}
}

func (r EstablishmentRequest) input() appcat.EstablishmentInput {
	return appcat.EstablishmentInput{Name: r.Name, Kind: r.Kind, Phone: r.Phone, Street: r.Street, Number: r.Number,
		District: r.District, City: r.City, State: r.State, ZipCode: r.ZipCode, Latitude: r.Latitude, Longitude: r.Longitude}
}

// ListEstablishments godoc
//
//	@Summary	Estabelecimentos do contratante (admin vê todos)
//	@Tags		estabelecimentos
//	@Security	BearerAuth
//	@Param		q		query		string	false	"busca"
//	@Success	200		{object}	Paged[EstablishmentDTO]
//	@Router		/establishments [get]
func (h *CatalogHandler) ListEstablishments(c *gin.Context) {
	p := page(c)
	items, total, err := h.svc.ListEstablishments(c.Request.Context(), middleware.Actor(c), c.Query("q"), p)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, paged(mapSlice(items, establishmentDTO), total, p))
}

// CreateEstablishment godoc
//
//	@Summary	Cadastra estabelecimento
//	@Tags		estabelecimentos
//	@Security	BearerAuth
//	@Param		body	body		EstablishmentRequest	true	"dados"
//	@Success	201		{object}	EstablishmentDTO
//	@Router		/establishments [post]
func (h *CatalogHandler) CreateEstablishment(c *gin.Context) {
	var req EstablishmentRequest
	if !bind(c, &req) {
		return
	}
	e, err := h.svc.CreateEstablishment(c.Request.Context(), middleware.Actor(c), req.input())
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusCreated, establishmentDTO(*e))
}

// GetEstablishment godoc
//
//	@Summary	Detalhe do estabelecimento
//	@Tags		estabelecimentos
//	@Security	BearerAuth
//	@Param		id	path		string	true	"id"
//	@Success	200	{object}	EstablishmentDTO
//	@Router		/establishments/{id} [get]
func (h *CatalogHandler) GetEstablishment(c *gin.Context) {
	id, ok := paramUUID(c, "id")
	if !ok {
		return
	}
	e, err := h.svc.OwnedEstablishment(c.Request.Context(), middleware.Actor(c), id)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, establishmentDTO(*e))
}

// UpdateEstablishment godoc
//
//	@Summary	Edita estabelecimento
//	@Tags		estabelecimentos
//	@Security	BearerAuth
//	@Param		id		path		string					true	"id"
//	@Param		body	body		EstablishmentRequest	true	"dados"
//	@Success	200		{object}	EstablishmentDTO
//	@Router		/establishments/{id} [put]
func (h *CatalogHandler) UpdateEstablishment(c *gin.Context) {
	id, ok := paramUUID(c, "id")
	var req EstablishmentRequest
	if !ok || !bind(c, &req) {
		return
	}
	e, err := h.svc.UpdateEstablishment(c.Request.Context(), middleware.Actor(c), id, req.input())
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, establishmentDTO(*e))
}

// DeleteEstablishment godoc
//
//	@Summary	Exclui estabelecimento (exclusão lógica)
//	@Tags		estabelecimentos
//	@Security	BearerAuth
//	@Param		id	path	string	true	"id"
//	@Success	204
//	@Router		/establishments/{id} [delete]
func (h *CatalogHandler) DeleteEstablishment(c *gin.Context) {
	id, ok := paramUUID(c, "id")
	if !ok {
		return
	}
	if err := h.svc.DeleteEstablishment(c.Request.Context(), middleware.Actor(c), id); err != nil {
		fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
