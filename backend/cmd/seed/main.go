// Command seed popula o banco com dados de demonstração (contratante, freelancers,
// eventos passados e futuros, candidaturas, presença, pagamentos e avaliações).
//
// Tudo passa pelos casos de uso reais — as mesmas regras de negócio da API — com
// um relógio controlado para "viver" o evento passado. É idempotente: se os
// usuários de demonstração já existem, não faz nada.
//
//	docker compose run --rm --entrypoint /app/seed backend
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/will-ferr/Freela-Eventos/backend/config"
	appcat "github.com/will-ferr/Freela-Eventos/backend/internal/application/catalog"
	appfin "github.com/will-ferr/Freela-Eventos/backend/internal/application/finance"
	appid "github.com/will-ferr/Freela-Eventos/backend/internal/application/identity"
	appst "github.com/will-ferr/Freela-Eventos/backend/internal/application/staffing"
	"github.com/will-ferr/Freela-Eventos/backend/internal/bootstrap"
	"github.com/will-ferr/Freela-Eventos/backend/internal/domain/catalog"
	"github.com/will-ferr/Freela-Eventos/backend/internal/domain/shared"
	"github.com/will-ferr/Freela-Eventos/backend/internal/infrastructure/persistence/postgres"
)

const (
	demoPassword = "Demo12345"
	demoDomain   = "@demo.workevent.local"
)

type clock struct{ t time.Time }

func (c *clock) Now() time.Time      { return c.t }
func (c *clock) Set(t time.Time)     { c.t = t.UTC() }
func (c *clock) Add(d time.Duration) { c.t = c.t.Add(d) }

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "seed falhou:", err)
		os.Exit(1)
	}
}

type seeder struct {
	ctx      context.Context
	clk      *clock
	loc      *time.Location
	identity *appid.Service
	catalog  *appcat.Service
	staffing *appst.Service
	finance  *appfin.Service
	cats     map[string]uuid.UUID
}

func run() error {
	cfg, err := config.Load(os.LookupEnv)
	if err != nil {
		return err
	}
	log := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelWarn}))
	ctx := context.Background()
	db, err := postgres.Open(ctx, cfg.DB, log)
	if err != nil {
		return err
	}
	var exists int64
	if err := db.Table("users").Where("email = ?", "contratante"+demoDomain).Count(&exists).Error; err != nil {
		return err
	}
	loc, _ := time.LoadLocation("America/Sao_Paulo")
	if loc == nil {
		loc = time.FixedZone("BRT", -3*60*60)
	}
	now := time.Now().In(loc)
	clk := &clock{}
	clk.Set(now.AddDate(0, 0, -30))
	app, err := bootstrap.Build(db, log, bootstrap.Options{JWTSecret: cfg.Auth.JWTSecret, AccessTTL: cfg.Auth.AccessTTL,
		RefreshTTL: cfg.Auth.RefreshTTL, DataKey: cfg.Auth.DataKey, AppURL: cfg.PublicURL, UploadDir: cfg.Storage.UploadDir,
		Mailer: bootstrap.MailerFunc(func(context.Context, appid.Email) error { return nil }), SyncMail: true, Now: clk.Now})
	if err != nil {
		return err
	}
	s := &seeder{ctx: ctx, clk: clk, loc: loc, identity: app.Identity, catalog: app.Catalog, staffing: app.Staffing,
		finance: app.Finance, cats: map[string]uuid.UUID{}}
	if exists > 0 {
		return s.refresh(db, now)
	}
	if err := s.seed(now); err != nil {
		return err
	}
	// Contas de demonstração já entram com e-mail confirmado.
	if err := db.Exec(`UPDATE users SET email_verified_at = now() WHERE email LIKE ?`, "%"+demoDomain).Error; err != nil {
		return err
	}
	fmt.Println("Dados de demonstração criados. Senha de todas as contas:", demoPassword)
	fmt.Println("  contratante" + demoDomain + "   (Bar Estrela / Casa Aurora)")
	for _, f := range freelancers {
		fmt.Println("  " + f.email + demoDomain)
	}
	return nil
}

type freelancerSeed struct {
	email, name, city, bio string
	skills                 map[string]int
}

var freelancers = []freelancerSeed{
	{"ana.bartender", "Ana Ribeiro", "São Paulo", "Bartender há 6 anos, especialista em coquetelaria autoral e open bar para eventos.",
		map[string]int{"bartender": 6, "barman": 4}},
	{"bruno.garcom", "Bruno Costa", "São Paulo", "Garçom com experiência em casamentos, formaturas e eventos corporativos.",
		map[string]int{"garcom": 5, "staff-de-eventos": 2}},
	{"carla.seguranca", "Carla Mendes", "Osasco", "Segurança com curso de vigilante e experiência em casas noturnas.",
		map[string]int{"seguranca": 8}},
	{"diego.barback", "Diego Alves", "São Paulo", "Começando na área de bar; pontual e rápido na reposição.",
		map[string]int{"barback": 1, "auxiliar-de-limpeza": 2}},
}

func (s *seeder) seed(now time.Time) error {
	contractor, err := s.register("contratante", "Marina Estrela", "contractor")
	if err != nil {
		return err
	}
	if _, err := s.identity.UpdateAccount(s.ctx, contractor, appid.AccountInput{Name: "Marina Estrela", Phone: "11988887777",
		CompanyName: "Estrela Entretenimento Ltda", Document: "12345678000195", City: "São Paulo", State: "SP"}); err != nil {
		return fmt.Errorf("perfil do contratante: %w", err)
	}
	cats, err := s.catalog.ListCategories(s.ctx, contractor)
	if err != nil {
		return err
	}
	for _, c := range cats {
		s.cats[c.Slug] = c.ID
	}

	var team []shared.Actor
	for _, f := range freelancers {
		a, err := s.register(f.email, f.name, "freelancer")
		if err != nil {
			return err
		}
		if _, err := s.identity.UpdateAccount(s.ctx, a, appid.AccountInput{Name: f.name, Phone: "11977776666",
			Bio: f.bio, City: f.city, State: "SP"}); err != nil {
			return err
		}
		var skills []appcat.SkillInput
		for slug, years := range f.skills {
			skills = append(skills, appcat.SkillInput{CategoryID: s.cats[slug], YearsExperience: years})
		}
		if _, err := s.catalog.SetSkills(s.ctx, a, skills); err != nil {
			return fmt.Errorf("habilidades de %s: %w", f.name, err)
		}
		// Quinta a sábado à noite (atravessando a meia-noite) e domingo à tarde.
		avail := []catalog.Availability{{Weekday: 4, StartTime: "18:00", EndTime: "03:00"},
			{Weekday: 5, StartTime: "18:00", EndTime: "05:00"}, {Weekday: 6, StartTime: "16:00", EndTime: "05:00"},
			{Weekday: 0, StartTime: "12:00", EndTime: "20:00"}}
		if _, err := s.catalog.SetAvailability(s.ctx, a, avail); err != nil {
			return err
		}
		if _, err := s.catalog.AddExperience(s.ctx, a, appcat.ExperienceInput{Title: f.name[:1] + " — eventos",
			Company: "Freelancer", Description: f.bio, StartDate: now.AddDate(-2, 0, 0)}); err != nil {
			return err
		}
		team = append(team, a)
	}

	bar, err := s.catalog.CreateEstablishment(s.ctx, contractor, appcat.EstablishmentInput{Name: "Bar Estrela", Kind: "bar",
		Phone: "1133334444", Street: "Rua Augusta", Number: "1500", District: "Consolação", City: "São Paulo", State: "SP",
		ZipCode: "01304001"})
	if err != nil {
		return fmt.Errorf("estabelecimento: %w", err)
	}
	casa, err := s.catalog.CreateEstablishment(s.ctx, contractor, appcat.EstablishmentInput{Name: "Casa Aurora", Kind: "venue",
		Street: "Rua dos Pinheiros", Number: "800", District: "Pinheiros", City: "São Paulo", State: "SP", ZipCode: "05422001"})
	if err != nil {
		return err
	}

	// ---- evento passado: concluído, com presença, pagamentos e avaliações ----
	past := s.at(now.AddDate(0, 0, -8), 21)
	s.clk.Set(past.AddDate(0, 0, -6))
	ev, err := s.staffing.CreateEvent(s.ctx, contractor, appst.EventInput{EstablishmentID: bar.ID, Name: "Sexta do Rock",
		Description: "Banda ao vivo e open bar das 21h às 2h.", StartsAt: past, EndsAt: past.Add(5 * time.Hour)})
	if err != nil {
		return fmt.Errorf("evento passado: %w", err)
	}
	bartender, err := s.opportunity(contractor, ev.ID, "bartender", "Bartender para open bar", 1, 4500, "hourly")
	if err != nil {
		return err
	}
	garcom, err := s.opportunity(contractor, ev.ID, "garcom", "Garçom para área VIP", 1, 18000, "fixed")
	if err != nil {
		return err
	}
	w1, err := s.hire(contractor, team[0], bartender, "Já trabalhei em open bar de 500 pessoas.")
	if err != nil {
		return err
	}
	w2, err := s.hire(contractor, team[1], garcom, "Disponível e com uniforme próprio.")
	if err != nil {
		return err
	}
	s.clk.Set(past.Add(-20 * time.Minute))
	if _, err := s.staffing.StartEvent(s.ctx, contractor, ev.ID); err != nil {
		return fmt.Errorf("iniciar evento: %w", err)
	}
	if _, err := s.staffing.CheckIn(s.ctx, team[0], w1, appst.CheckInput{}); err != nil {
		return fmt.Errorf("check-in: %w", err)
	}
	s.clk.Set(past.Add(17 * time.Minute)) // chegou atrasado
	if _, err := s.staffing.CheckIn(s.ctx, team[1], w2, appst.CheckInput{}); err != nil {
		return err
	}
	s.clk.Set(past.Add(5*time.Hour + 5*time.Minute))
	for i, w := range []uuid.UUID{w1, w2} {
		if _, err := s.staffing.CheckOut(s.ctx, team[i], w); err != nil {
			return fmt.Errorf("check-out: %w", err)
		}
	}
	s.clk.Add(30 * time.Minute)
	if _, err := s.staffing.CompleteEvent(s.ctx, contractor, ev.ID); err != nil {
		return fmt.Errorf("concluir evento: %w", err)
	}
	s.clk.Add(24 * time.Hour)
	if _, err := s.finance.RegisterPayment(s.ctx, contractor, appfin.PaymentInput{WorkerID: w1, Method: "pix", Paid: true}); err != nil {
		return fmt.Errorf("pagamento: %w", err)
	}
	due := s.clk.Now().AddDate(0, 0, 10)
	if _, err := s.finance.RegisterPayment(s.ctx, contractor, appfin.PaymentInput{WorkerID: w2, Method: "pix", DueDate: &due}); err != nil {
		return err
	}
	reviews := []struct {
		who    shared.Actor
		worker uuid.UUID
		rating int
		text   string
	}{
		{contractor, w1, 5, "Drinks impecáveis e muito ágil no pico."},
		{team[0], w1, 5, "Equipe organizada e pagamento no dia seguinte."},
		{contractor, w2, 4, "Ótimo atendimento; chegou alguns minutos atrasado."},
	}
	for _, r := range reviews {
		if _, err := s.finance.CreateReview(s.ctx, r.who, r.worker, r.rating, r.text); err != nil {
			return fmt.Errorf("avaliação: %w", err)
		}
	}

	return s.upcoming(now, contractor, team, bar.ID, casa.ID)
}

// upcoming cria os próximos eventos (vagas abertas, candidaturas pendentes e uma
// escala). Também é usado para "renovar" a demonstração quando as datas passam.
func (s *seeder) upcoming(now time.Time, contractor shared.Actor, team []shared.Actor, bar, casa uuid.UUID) error {
	s.clk.Set(now.Add(-2 * time.Hour))
	soon := s.at(nextWeekday(now, time.Friday), 22)
	show, err := s.staffing.CreateEvent(s.ctx, contractor, appst.EventInput{EstablishmentID: bar, Name: "Noite Latina",
		Description: "Festa com DJ e aulas de salsa.", StartsAt: soon, EndsAt: soon.Add(6 * time.Hour)})
	if err != nil {
		return fmt.Errorf("evento futuro: %w", err)
	}
	b2, err := s.opportunity(contractor, show.ID, "bartender", "Bartender — drinks tropicais", 2, 5000, "hourly")
	if err != nil {
		return err
	}
	g2, err := s.opportunity(contractor, show.ID, "garcom", "Garçom de salão", 3, 20000, "fixed")
	if err != nil {
		return err
	}
	sec, err := s.opportunity(contractor, show.ID, "seguranca", "Segurança de portaria", 1, 25000, "daily")
	if err != nil {
		return err
	}
	if _, err := s.hire(contractor, team[0], b2, "Conte comigo de novo!"); err != nil {
		return err
	}
	for _, p := range []struct {
		who shared.Actor
		opp uuid.UUID
		msg string
	}{{team[1], g2, "Posso chegar 1h antes para montar o salão."}, {team[2], sec, "Tenho curso de vigilante em dia."},
		{team[3], b2, "Quero ganhar experiência como bartender."}} {
		if _, err := s.staffing.Apply(s.ctx, p.who, p.opp, p.msg); err != nil {
			return fmt.Errorf("candidatura: %w", err)
		}
	}

	wedding := s.at(nextWeekday(now, time.Saturday).AddDate(0, 0, 7), 19)
	party, err := s.staffing.CreateEvent(s.ctx, contractor, appst.EventInput{EstablishmentID: casa, Name: "Casamento Lima & Souza",
		Description: "Recepção para 180 convidados.", StartsAt: wedding, EndsAt: wedding.Add(7 * time.Hour)})
	if err != nil {
		return err
	}
	for _, o := range []struct {
		slug, title string
		slots       int
		pay         int64
		kind        string
	}{{"garcom", "Garçom para recepção de casamento", 6, 22000, "fixed"}, {"hostess", "Hostess de recepção", 2, 4000, "hourly"},
		{"auxiliar-de-cozinha", "Auxiliar de cozinha", 2, 18000, "fixed"}} {
		if _, err := s.opportunity(contractor, party.ID, o.slug, o.title, o.slots, o.pay, o.kind); err != nil {
			return err
		}
	}
	return nil
}

// refresh mantém a demonstração "viva": se todos os eventos do contratante de
// demonstração já passaram, cria uma nova leva de eventos futuros.
func (s *seeder) refresh(db *gorm.DB, now time.Time) error {
	var future int64
	if err := db.Table("events e").Joins("JOIN establishments es ON es.id = e.establishment_id").
		Joins("JOIN users u ON u.id = es.contractor_id").
		Where("u.email = ? AND e.starts_at > ? AND e.status = 'scheduled' AND e.deleted_at IS NULL", "contratante"+demoDomain, now).
		Count(&future).Error; err != nil {
		return err
	}
	if future > 0 {
		fmt.Println("Dados de demonstração já existem e têm eventos futuros — nada a fazer.")
		return nil
	}
	id := func(email string) (uuid.UUID, error) {
		var row struct{ ID uuid.UUID }
		err := db.Table("users").Select("id").Where("email = ?", email).Take(&row).Error
		return row.ID, err
	}
	cid, err := id("contratante" + demoDomain)
	if err != nil {
		return err
	}
	contractor := shared.Actor{UserID: cid, Role: "contractor", EmailVerified: true}
	team := make([]shared.Actor, 0, len(freelancers))
	for _, f := range freelancers {
		fid, err := id(f.email + demoDomain)
		if err != nil {
			return fmt.Errorf("freelancer de demonstração %s ausente: %w", f.email, err)
		}
		team = append(team, shared.Actor{UserID: fid, Role: "freelancer", EmailVerified: true})
	}
	place := func(name string) (uuid.UUID, error) {
		var row struct{ ID uuid.UUID }
		err := db.Table("establishments").Select("id").
			Where("contractor_id = ? AND name = ? AND deleted_at IS NULL", cid, name).Take(&row).Error
		return row.ID, err
	}
	bar, err := place("Bar Estrela")
	if err != nil {
		return err
	}
	casa, err := place("Casa Aurora")
	if err != nil {
		return err
	}
	cats, err := s.catalog.ListCategories(s.ctx, contractor)
	if err != nil {
		return err
	}
	for _, c := range cats {
		s.cats[c.Slug] = c.ID
	}
	if err := s.upcoming(now, contractor, team, bar, casa); err != nil {
		return err
	}
	fmt.Println("Demonstração renovada: novos eventos futuros, vagas e candidaturas criados.")
	return nil
}

func (s *seeder) register(local, name, role string) (shared.Actor, error) {
	sess, err := s.identity.Register(s.ctx, appid.RegisterInput{Name: name, Email: local + demoDomain,
		Password: demoPassword, Phone: "11999990000", Role: role}, "seed")
	if err != nil {
		return shared.Actor{}, fmt.Errorf("cadastro de %s: %w", name, err)
	}
	return shared.Actor{UserID: sess.User.ID, Role: role, EmailVerified: true}, nil
}

func (s *seeder) opportunity(actor shared.Actor, event uuid.UUID, slug, title string, slots int, pay int64, payType string) (uuid.UUID, error) {
	o, err := s.staffing.CreateOpportunity(s.ctx, actor, appst.OpportunityInput{EventID: event, CategoryID: s.cats[slug],
		Title: title, Description: "Vaga de demonstração: " + title + ".", Requirements: "Pontualidade e uniforme preto.",
		Additional: "Alimentação no local.", Slots: slots, PayAmountCents: pay, PayType: payType})
	if err != nil {
		return uuid.Nil, fmt.Errorf("vaga %q: %w", title, err)
	}
	return o.ID, nil
}

func (s *seeder) hire(contractor, freelancer shared.Actor, opp uuid.UUID, msg string) (uuid.UUID, error) {
	app, err := s.staffing.Apply(s.ctx, freelancer, opp, msg)
	if err != nil {
		return uuid.Nil, fmt.Errorf("candidatura: %w", err)
	}
	w, err := s.staffing.Approve(s.ctx, contractor, app.ID, "Bem-vindo(a) à equipe!")
	if err != nil {
		return uuid.Nil, fmt.Errorf("aprovação: %w", err)
	}
	return w.ID, nil
}

// at devolve o dia informado às `hour` horas no fuso de São Paulo.
func (s *seeder) at(day time.Time, hour int) time.Time {
	d := day.In(s.loc)
	return time.Date(d.Year(), d.Month(), d.Day(), hour, 0, 0, 0, s.loc).UTC()
}

func nextWeekday(from time.Time, wd time.Weekday) time.Time {
	days := (int(wd) - int(from.Weekday()) + 7) % 7
	if days < 2 {
		days += 7 // sempre com folga para candidaturas
	}
	return from.AddDate(0, 0, days)
}
