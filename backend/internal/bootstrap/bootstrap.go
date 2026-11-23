// Package bootstrap faz a composição (injeção de dependências) da aplicação.
// É usado pelo cmd/api, pelo cmd/seed e pelos testes de integração — a mesma montagem.
package bootstrap

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	appcat "github.com/will-ferr/Freela-Eventos/backend/internal/application/catalog"
	appdash "github.com/will-ferr/Freela-Eventos/backend/internal/application/dashboard"
	appfin "github.com/will-ferr/Freela-Eventos/backend/internal/application/finance"
	appid "github.com/will-ferr/Freela-Eventos/backend/internal/application/identity"
	appnotify "github.com/will-ferr/Freela-Eventos/backend/internal/application/notify"
	appst "github.com/will-ferr/Freela-Eventos/backend/internal/application/staffing"
	"github.com/will-ferr/Freela-Eventos/backend/internal/domain/notify"
	"github.com/will-ferr/Freela-Eventos/backend/internal/domain/shared"
	"github.com/will-ferr/Freela-Eventos/backend/internal/infrastructure/mail"
	"github.com/will-ferr/Freela-Eventos/backend/internal/infrastructure/media"
	"github.com/will-ferr/Freela-Eventos/backend/internal/infrastructure/persistence/postgres"
	"github.com/will-ferr/Freela-Eventos/backend/internal/infrastructure/realtime"
	"github.com/will-ferr/Freela-Eventos/backend/internal/infrastructure/security"
	httpapi "github.com/will-ferr/Freela-Eventos/backend/internal/interfaces/http"
	"github.com/will-ferr/Freela-Eventos/backend/internal/interfaces/http/handler"
)

type Options struct {
	JWTSecret    string
	AccessTTL    time.Duration
	RefreshTTL   time.Duration
	CookieSecure bool
	DataKey      string       // vazio = derivada do JWTSecret
	AppURL       string       // base dos links enviados por e-mail
	UploadDir    string       // fotos de perfil
	Mailer       appid.Mailer // nil = só registra no log
	SyncMail     bool         // testes: envio síncrono
	Hasher       appid.Hasher // nil = bcrypt de produção
	Now          shared.Clock // nil = relógio do sistema
}

type App struct {
	Handlers *httpapi.APIHandlers
	Tokens   *security.TokenIssuer
	Identity *appid.Service
	Catalog  *appcat.Service
	Staffing *appst.Service
	Finance  *appfin.Service
	Hub      *realtime.Hub
	TOTP     *security.TOTP
}

func Build(db *gorm.DB, log *slog.Logger, o Options) (*App, error) {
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
	key := o.DataKey
	if key == "" {
		key = o.JWTSecret
	}
	box, err := security.NewCipher(key)
	if err != nil {
		return nil, err
	}
	photos, err := media.NewAvatarStore(o.UploadDir)
	if err != nil {
		return nil, err
	}
	mailer := o.Mailer
	if mailer == nil {
		mailer = MailerFunc(func(ctx context.Context, e appid.Email) error {
			return mail.Log{L: log}.Send(ctx, mail.Message{To: e.To, Subject: e.Subject})
		})
	}

	tx := postgres.NewTransactor(db)
	users, profiles := postgres.NewUserRepo(db), postgres.NewProfileRepo(db)
	categories, freelancers := postgres.NewCategoryRepo(db), postgres.NewFreelancerDataRepo(db)
	establishments := postgres.NewEstablishmentRepo(db)
	events, opps := postgres.NewEventRepo(db), postgres.NewOpportunityRepo(db)
	apps, workers, attendance := postgres.NewApplicationRepo(db), postgres.NewWorkerRepo(db), postgres.NewAttendanceRepo(db)

	hub := realtime.NewHub()
	notifier := appnotify.NewService(postgres.NewNotificationRepo(db), postgres.NewAuditRepo(db), log)
	notifier.OnCreated(func(userID uuid.UUID, n notify.Notification) {
		hub.Publish(userID, realtime.Event{Name: "notification", Data: n})
	})
	issuer := security.NewTokenIssuer(o.JWTSecret, o.AccessTTL)
	totp := security.NewTOTP("WorkEvent")

	identity := appid.NewService(appid.Deps{Tx: tx, Users: users, Profiles: profiles, Tokens: postgres.NewTokenRepo(db),
		UserTokens: postgres.NewUserTokenRepo(db), Hasher: hasher, Issuer: issuer, RefreshGen: security.RefreshTokens{},
		Audit: notifier, Mailer: mailer, TOTP: totp, Box: box, Photos: photos, Log: log, AppURL: o.AppURL,
		SyncMail: o.SyncMail, RefreshTTL: o.RefreshTTL, Now: now})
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
		Catalog:  catalog,
		Staffing: staffing,
		Finance:  finance,
		Hub:      hub,
		TOTP:     totp,
		Handlers: &httpapi.APIHandlers{
			Auth:     handler.NewAuthHandler(identity, o.CookieSecure),
			Catalog:  handler.NewCatalogHandler(catalog),
			Staffing: handler.NewStaffingHandler(staffing),
			Finance:  handler.NewFinanceHandler(finance),
			Platform: handler.NewPlatformHandler(dash, notifier, identity),
			Stream:   handler.NewStreamHandler(issuer, hub, notifier),
			Photos:   photos,
		},
	}, nil
}

// MailerFunc adapta uma função à porta de e-mail.
type MailerFunc func(ctx context.Context, e appid.Email) error

func (f MailerFunc) Send(ctx context.Context, e appid.Email) error { return f(ctx, e) }

// SMTPMailer adapta o cliente SMTP à porta da aplicação.
func SMTPMailer(cfg mail.Config) (appid.Mailer, error) {
	s, err := mail.NewSMTP(cfg)
	if err != nil {
		return nil, fmt.Errorf("configuração de e-mail: %w", err)
	}
	return MailerFunc(func(ctx context.Context, e appid.Email) error {
		return s.Send(ctx, mail.Message{To: e.To, Subject: e.Subject, Text: e.Text, HTML: e.HTML})
	}), nil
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
