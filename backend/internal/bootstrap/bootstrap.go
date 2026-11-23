// Package bootstrap faz a composição (injeção de dependências) da aplicação.
// É usado pelo cmd/api e pelos testes de integração — a mesma montagem nos dois.
package bootstrap

import (
	"context"
	"log/slog"
	"time"

	"gorm.io/gorm"

	appcat "github.com/will-ferr/Freela-Eventos/backend/internal/application/catalog"
	appdash "github.com/will-ferr/Freela-Eventos/backend/internal/application/dashboard"
	appfin "github.com/will-ferr/Freela-Eventos/backend/internal/application/finance"
	appid "github.com/will-ferr/Freela-Eventos/backend/internal/application/identity"
	appnotify "github.com/will-ferr/Freela-Eventos/backend/internal/application/notify"
	appst "github.com/will-ferr/Freela-Eventos/backend/internal/application/staffing"
	"github.com/will-ferr/Freela-Eventos/backend/internal/domain/shared"
	"github.com/will-ferr/Freela-Eventos/backend/internal/infrastructure/persistence/postgres"
	"github.com/will-ferr/Freela-Eventos/backend/internal/infrastructure/security"
	httpapi "github.com/will-ferr/Freela-Eventos/backend/internal/interfaces/http"
	"github.com/will-ferr/Freela-Eventos/backend/internal/interfaces/http/handler"
)

type Options struct {
	JWTSecret    string
	AccessTTL    time.Duration
	RefreshTTL   time.Duration
	CookieSecure bool
	Hasher       appid.Hasher // nil = bcrypt de produção
	Now          shared.Clock // nil = relógio do sistema
}

type App struct {
	Handlers *httpapi.APIHandlers
	Tokens   *security.TokenIssuer
	Identity *appid.Service
}

func Build(db *gorm.DB, log *slog.Logger, o Options) *App {
	loc, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		loc = time.FixedZone("BRT", -3*60*60)
	}
	hasher := o.Hasher
	if hasher == nil {
		hasher = security.NewPasswordHasher()
	}
	now := o.Now
	if now == nil {
		now = shared.SystemClock
	}

	tx := postgres.NewTransactor(db)
	users, profiles := postgres.NewUserRepo(db), postgres.NewProfileRepo(db)
	categories, freelancers := postgres.NewCategoryRepo(db), postgres.NewFreelancerDataRepo(db)
	establishments := postgres.NewEstablishmentRepo(db)
	events, opps := postgres.NewEventRepo(db), postgres.NewOpportunityRepo(db)
	apps, workers, attendance := postgres.NewApplicationRepo(db), postgres.NewWorkerRepo(db), postgres.NewAttendanceRepo(db)

	notifier := appnotify.NewService(postgres.NewNotificationRepo(db), postgres.NewAuditRepo(db), log)
	issuer := security.NewTokenIssuer(o.JWTSecret, o.AccessTTL)

	identity := appid.NewService(appid.Deps{Tx: tx, Users: users, Profiles: profiles, Tokens: postgres.NewTokenRepo(db),
		Hasher: hasher, Issuer: issuer, RefreshGen: security.RefreshTokens{}, Audit: notifier, RefreshTTL: o.RefreshTTL, Now: now})
	catalog := appcat.NewService(appcat.Deps{Tx: tx, Categories: categories, Freelancers: freelancers,
		Establishments: establishments, Users: users, Profiles: profiles, Relations: workers, Audit: notifier, Now: now})
	staffing := appst.NewService(appst.Deps{Tx: tx, Events: events, Opportunities: opps, Applications: apps,
		Workers: workers, Attendance: attendance, Establishments: establishments, Categories: categories,
		Freelancers: freelancers, Notifier: notifier, Audit: notifier, Location: loc, Now: now})
	finance := appfin.NewService(appfin.Deps{Tx: tx, Payments: postgres.NewPaymentRepo(db), Reviews: postgres.NewReviewRepo(db),
		Work: postgres.NewWorkRepo(db), Notifier: notifier, Audit: notifier, Now: now})
	dash := appdash.NewService(postgres.NewDashboardRepo(db), workers, loc)

	return &App{
		Tokens:   issuer,
		Identity: identity,
		Handlers: &httpapi.APIHandlers{
			Auth:     handler.NewAuthHandler(identity, o.CookieSecure),
			Catalog:  handler.NewCatalogHandler(catalog),
			Staffing: handler.NewStaffingHandler(staffing),
			Finance:  handler.NewFinanceHandler(finance),
			Platform: handler.NewPlatformHandler(dash, notifier, identity),
		},
	}
}

// EnsureAdmin cria o primeiro administrador se ainda não existir nenhum.
func (a *App) EnsureAdmin(ctx context.Context, log *slog.Logger, email, name, password string) error {
	if email == "" || password == "" {
		return nil
	}
	created, err := a.Identity.EnsureAdmin(ctx, email, name, password)
	if created {
		log.InfoContext(ctx, "administrador inicial criado", slog.String("email", email))
	}
	return err
}
