// Package http monta o roteador Gin com middlewares e rotas.
package http

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
	"go.opentelemetry.io/contrib/instrumentation/github.com/gin-gonic/gin/otelgin"

	"github.com/will-ferr/Freela-Eventos/backend/config"
	_ "github.com/will-ferr/Freela-Eventos/backend/docs" // spec Swagger gerada
	"github.com/will-ferr/Freela-Eventos/backend/internal/infrastructure/telemetry"
	"github.com/will-ferr/Freela-Eventos/backend/internal/interfaces/http/handler"
	"github.com/will-ferr/Freela-Eventos/backend/internal/interfaces/http/middleware"
	"github.com/will-ferr/Freela-Eventos/backend/internal/interfaces/http/response"
)

const (
	APIPrefix = "/api/v1"
	// MaxBodyBytes limita o corpo das requisições (só JSON pequeno; sem upload).
	MaxBodyBytes = 1 << 20
	docsPrefix   = APIPrefix + "/docs"
)

type Deps struct {
	Config      *config.Config
	Logger      *slog.Logger
	Metrics     *telemetry.Metrics
	Health      handler.ReadinessChecker
	RateLimiter middleware.Limiter
	// AuthLimiter é mais restrito: protege login/cadastro contra força bruta.
	AuthLimiter middleware.Limiter
	Tokens      middleware.TokenParser
	API         *APIHandlers // nil nos testes que só exercitam a fundação
}

// APIHandlers agrupa os handlers de negócio (etapas 2 a 7).
type APIHandlers struct {
	Auth     *handler.AuthHandler
	Catalog  *handler.CatalogHandler
	Staffing *handler.StaffingHandler
	Finance  *handler.FinanceHandler
	Platform *handler.PlatformHandler
	Stream   *handler.StreamHandler
	Photos   handler.PhotoFiles
}

func NewRouter(d Deps) (*gin.Engine, error) {
	if d.Config.IsProduction() {
		gin.SetMode(gin.ReleaseMode)
	}

	r := gin.New()
	r.HandleMethodNotAllowed = true
	// Sem proxies confiáveis, ClientIP() usa o RemoteAddr; atrás do Nginx é
	// preciso configurar a rede dele, senão todos os usuários teriam o mesmo IP.
	if err := r.SetTrustedProxies(d.Config.HTTP.TrustedProxies); err != nil {
		return nil, err
	}

	liveRoute := APIPrefix + "/health/live"
	readyRoute := APIPrefix + "/health/ready"

	// Ordem importa: o span do OTel nasce primeiro (trace_id disponível para
	// os logs); Recovery fica dentro de AccessLog/Metrics para que um panic
	// ainda seja registrado como 500.
	r.Use(
		otelgin.Middleware(d.Config.Telemetry.ServiceName,
			otelgin.WithFilter(func(req *http.Request) bool {
				p := req.URL.Path
				// O stream SSE é longo e leva o ticket na query: fora dos traces.
				return p != liveRoute && p != readyRoute && p != "/metrics" && p != APIPrefix+"/notifications/stream"
			}),
		),
		middleware.RequestID(),
		middleware.AccessLog(d.Logger, liveRoute, readyRoute, "/metrics"),
		middleware.Metrics(d.Metrics),
		middleware.Recovery(d.Logger, d.Metrics),
		middleware.SecurityHeaders(docsPrefix),
		middleware.CORS(d.Config.CORS.AllowedOrigins),
		middleware.BodyLimit(MaxBodyBytes, map[string]int64{APIPrefix + "/me/photo": handler.MaxPhotoBytes}),
	)

	// /metrics fica fora de /api: o Nginx só expõe /api publicamente, então o
	// endpoint é acessível apenas pela rede interna (Prometheus).
	r.GET("/metrics", gin.WrapH(d.Metrics.Handler()))

	api := r.Group(APIPrefix)
	if d.Config.RateLimit.Enabled && d.RateLimiter != nil {
		api.Use(middleware.RateLimit(d.RateLimiter, d.Metrics.RateLimited.Inc))
	}

	healthH := handler.NewHealthHandler(d.Health)
	api.GET("/health/live", healthH.Live)
	api.GET("/health/ready", healthH.Ready)

	if d.API != nil {
		registerAPI(api, d)
	}

	if d.Config.Swagger {
		api.GET("/docs/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))
	}

	r.NoRoute(func(c *gin.Context) {
		response.AbortWith(c, http.StatusNotFound, "ROUTE_NOT_FOUND", "Recurso não encontrado.")
	})
	r.NoMethod(func(c *gin.Context) {
		response.AbortWith(c, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Método não permitido para este recurso.")
	})

	return r, nil
}

func registerAPI(api *gin.RouterGroup, d Deps) {
	h := d.API
	const (
		admin      = "admin"
		contractor = "contractor"
		freelancer = "freelancer"
	)
	role := middleware.RequireRole

	auth := api.Group("/auth")
	// Limite estrito só onde há senha (força bruta). /refresh roda a cada carregamento
	// do app e já é protegido por token opaco + detecção de reuso + limite global.
	credentials := []gin.HandlerFunc{}
	if d.AuthLimiter != nil && d.Config.RateLimit.Enabled {
		credentials = append(credentials, middleware.RateLimit(d.AuthLimiter, d.Metrics.RateLimited.Inc))
	}
	auth.POST("/register", append(credentials, h.Auth.Register)...)
	auth.POST("/login", append(credentials, h.Auth.Login)...)
	auth.POST("/mfa", append(credentials, h.Auth.CompleteMFA)...)
	auth.POST("/forgot-password", append(credentials, h.Auth.ForgotPassword)...)
	auth.POST("/reset-password", append(credentials, h.Auth.ResetPassword)...)
	auth.POST("/verify-email", append(credentials, h.Auth.VerifyEmail)...)
	auth.POST("/refresh", h.Auth.Refresh)
	auth.POST("/logout", h.Auth.Logout)

	// Públicas sem sessão: fotos de perfil e o stream (autenticado por ticket).
	if h.Photos != nil {
		api.GET("/files/photos/:name", handler.ServePhoto(h.Photos))
	}
	if h.Stream != nil {
		api.GET("/notifications/stream", h.Stream.Stream)
	}

	p := api.Group("", middleware.RequireAuth(d.Tokens))
	verified := middleware.RequireVerifiedEmail()

	// Conta (todos os perfis)
	p.GET("/me", h.Auth.Me)
	p.PUT("/me", h.Auth.UpdateMe)
	p.POST("/me/password", h.Auth.ChangePassword)
	p.POST("/me/verify-email/resend", append(credentials, h.Auth.ResendVerification)...)
	p.POST("/me/mfa/setup", h.Auth.SetupMFA)
	p.POST("/me/mfa/enable", h.Auth.EnableMFA)
	p.POST("/me/mfa/disable", h.Auth.DisableMFA)
	p.POST("/me/mfa/recovery-codes", h.Auth.RecoveryCodes)
	p.PUT("/me/photo", role(freelancer), h.Auth.UploadPhoto)
	p.DELETE("/me/photo", role(freelancer), h.Auth.DeletePhoto)
	if h.Stream != nil {
		p.POST("/notifications/stream-ticket", h.Stream.StreamTicket)
	}
	p.GET("/categories", h.Catalog.Categories)
	p.GET("/dashboard", h.Platform.Dashboard)
	p.GET("/notifications", h.Platform.Notifications)
	p.GET("/notifications/unread-count", h.Platform.UnreadCount)
	p.POST("/notifications/read", h.Platform.MarkRead)
	p.GET("/users/:id/reviews", h.Finance.UserReviews)
	p.POST("/reviews", role(contractor, freelancer), h.Finance.CreateReview)
	p.GET("/me/pending-reviews", role(contractor, freelancer), h.Finance.PendingReviews)
	p.GET("/schedule", role(contractor, freelancer, admin), h.Staffing.Schedule)
	p.GET("/payments", h.Finance.ListPayments)
	p.GET("/finance/report", role(contractor, freelancer, admin), h.Finance.Report)
	p.GET("/opportunities", h.Staffing.SearchOpportunities)
	p.GET("/opportunities/:id", h.Staffing.GetOpportunity)
	p.GET("/freelancers/:id", role(contractor, admin, freelancer), h.Catalog.FreelancerProfile)
	p.POST("/workers/:id/cancel", role(contractor, freelancer, admin), h.Staffing.CancelWorker)

	// Freelancer
	f := p.Group("", role(freelancer))
	f.GET("/me/professional", h.Catalog.MyProfessional)
	f.PUT("/me/skills", h.Catalog.SetSkills)
	f.POST("/me/experiences", h.Catalog.AddExperience)
	f.DELETE("/me/experiences/:id", h.Catalog.DeleteExperience)
	f.PUT("/me/availability", h.Catalog.SetAvailability)
	f.GET("/me/applications", h.Staffing.MyApplications)
	f.POST("/opportunities/:id/applications", verified, h.Staffing.Apply)
	f.POST("/applications/:id/withdraw", h.Staffing.Withdraw)
	f.POST("/workers/:id/check-in", h.Staffing.CheckIn)
	f.POST("/workers/:id/check-out", h.Staffing.CheckOut)

	// Contratante (admin também acessa para suporte)
	c := p.Group("", role(contractor, admin))
	c.GET("/establishments", h.Catalog.ListEstablishments)
	c.GET("/establishments/:id", h.Catalog.GetEstablishment)
	c.GET("/events", h.Staffing.ListEvents)
	c.GET("/events/:id", h.Staffing.GetEvent)
	c.GET("/events/:id/roster", h.Staffing.Roster)
	c.GET("/opportunities/:id/applications", h.Staffing.OpportunityApplications)

	// Escrita: só contratante (regra: apenas contratantes publicam oportunidades)
	w := p.Group("", role(contractor))
	w.POST("/establishments", h.Catalog.CreateEstablishment)
	w.PUT("/establishments/:id", h.Catalog.UpdateEstablishment)
	w.DELETE("/establishments/:id", h.Catalog.DeleteEstablishment)
	w.POST("/events", h.Staffing.CreateEvent)
	w.PUT("/events/:id", h.Staffing.UpdateEvent)
	w.POST("/events/:id/cancel", h.Staffing.CancelEvent)
	w.POST("/events/:id/start", h.Staffing.StartEvent)
	w.POST("/events/:id/complete", h.Staffing.CompleteEvent)
	w.POST("/opportunities", verified, h.Staffing.CreateOpportunity)
	w.PUT("/opportunities/:id", h.Staffing.UpdateOpportunity)
	w.POST("/opportunities/:id/cancel", h.Staffing.CancelOpportunity)
	w.POST("/applications/:id/approve", h.Staffing.Approve)
	w.POST("/applications/:id/reject", h.Staffing.Reject)
	w.PUT("/workers/:id/attendance", h.Staffing.ConfirmAttendance)
	w.POST("/payments", h.Finance.RegisterPayment)
	w.POST("/payments/:id/pay", h.Finance.MarkPaid)
	w.POST("/payments/:id/cancel", h.Finance.CancelPayment)

	// Administração
	a := p.Group("/admin", role(admin), middleware.RequireMFA(d.Config.Auth.MFARequiredAdmin))
	a.GET("/users", h.Platform.ListUsers)
	a.POST("/users/:id/status", h.Platform.SetUserStatus)
	a.POST("/categories", h.Catalog.CreateCategory)
	a.PUT("/categories/:id", h.Catalog.UpdateCategory)
}
