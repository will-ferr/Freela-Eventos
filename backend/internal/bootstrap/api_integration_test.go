//go:build integration

// Testes de ponta a ponta da API contra PostgreSQL real, usando a mesma composição da produção.
//
//	TEST_DATABASE_URL=postgres://... go test -tags=integration ./internal/bootstrap/
package bootstrap_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang-migrate/migrate/v4"
	"github.com/will-ferr/Freela-Eventos/backend/config"
	"github.com/will-ferr/Freela-Eventos/backend/internal/application/health"
	appid "github.com/will-ferr/Freela-Eventos/backend/internal/application/identity"
	"github.com/will-ferr/Freela-Eventos/backend/internal/bootstrap"
	"github.com/will-ferr/Freela-Eventos/backend/internal/infrastructure/persistence/postgres"
	"github.com/will-ferr/Freela-Eventos/backend/internal/infrastructure/security"
	"github.com/will-ferr/Freela-Eventos/backend/internal/infrastructure/telemetry"
	httpapi "github.com/will-ferr/Freela-Eventos/backend/internal/interfaces/http"
	"github.com/will-ferr/Freela-Eventos/backend/migrations"
	"gorm.io/gorm"
)

// ---------- infraestrutura do teste ----------

type clock struct {
	mu     sync.Mutex
	offset time.Duration
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return time.Now().UTC().Add(c.offset)
}
func (c *clock) Set(t time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.offset = time.Until(t)
}

type env struct {
	t      *testing.T
	server http.Handler
	db     *gorm.DB
	clock  *clock
	app    *bootstrap.App
	mail   *mailbox
}

// mailbox captura os e-mails enviados (o envio é síncrono nos testes).
type mailbox struct {
	mu   sync.Mutex
	sent []appid.Email
}

func (m *mailbox) Send(_ context.Context, e appid.Email) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sent = append(m.sent, e)
	return nil
}

func (m *mailbox) to(addr string) []appid.Email {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []appid.Email
	for _, e := range m.sent {
		if e.To == addr {
			out = append(out, e)
		}
	}
	return out
}

var linkToken = regexp.MustCompile(`token=([A-Za-z0-9_-]+)`)

// lastToken extrai o token do último link enviado para o endereço.
func (e *env) lastToken(addr string) string {
	e.t.Helper()
	msgs := e.mail.to(addr)
	if len(msgs) == 0 {
		e.t.Fatalf("nenhum e-mail para %s", addr)
	}
	m := linkToken.FindStringSubmatch(msgs[len(msgs)-1].Text)
	if m == nil {
		e.t.Fatalf("e-mail sem link: %s", msgs[len(msgs)-1].Text)
	}
	return m[1]
}

var (
	setupOnce sync.Once
	sharedDB  *gorm.DB
)

func dbConfig(t *testing.T) config.DBConfig {
	raw := os.Getenv("TEST_DATABASE_URL")
	if raw == "" {
		t.Skip("TEST_DATABASE_URL não definido")
	}
	u, _ := url.Parse(raw)
	pass, _ := u.User.Password()
	port, _ := strconv.Atoi(u.Port())
	return config.DBConfig{Host: u.Hostname(), Port: port, User: u.User.Username(), Password: pass,
		Name: strings.TrimPrefix(u.Path, "/"), SSLMode: u.Query().Get("sslmode"),
		MaxOpenConns: 10, MaxIdleConns: 5, ConnMaxLifetime: time.Minute, SlowQuery: time.Second}
}

func newEnv(t *testing.T, cfgOverrides ...map[string]string) *env {
	t.Helper()
	cfg := dbConfig(t)
	setupOnce.Do(func() {
		m, err := migrations.New(cfg.URL())
		if err != nil {
			t.Fatal(err)
		}
		// Desce com os scripts down (testando-os) e sobe de novo do zero.
		if err := m.Down(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
			t.Fatalf("migrations down: %v", err)
		}
		m.Close()
		if err := migrations.Up(cfg.URL()); err != nil {
			t.Fatalf("migrations up: %v", err)
		}
		if sharedDB, err = postgres.Open(context.Background(), cfg, slog.New(slog.DiscardHandler)); err != nil {
			t.Fatal(err)
		}
	})
	if sharedDB == nil {
		t.Fatal("banco de testes não inicializado (veja o primeiro erro)")
	}
	// Cada teste começa com o banco limpo (categorias da migration são mantidas).
	if err := sharedDB.Exec(`TRUNCATE users, refresh_tokens, freelancer_profiles, contractor_profiles, freelancer_skills,
		freelancer_experiences, availabilities, establishments, events, opportunities, applications, event_workers,
		attendances, payments, reviews, notifications, audit_logs, user_tokens RESTART IDENTITY CASCADE`).Error; err != nil {
		t.Fatal(err)
	}

	clk := &clock{}
	mb := &mailbox{}
	app, err := bootstrap.Build(sharedDB, slog.New(slog.DiscardHandler), bootstrap.Options{
		JWTSecret: strings.Repeat("s", 32), AccessTTL: 15 * time.Minute, RefreshTTL: 24 * time.Hour,
		Hasher: security.NewTestHasher(), Now: clk.Now, Mailer: mb, SyncMail: true,
		AppURL: "http://app.teste", UploadDir: t.TempDir(),
	})
	if err != nil {
		t.Fatal(err)
	}
	vars := map[string]string{"APP_ENV": "test", "DB_PASSWORD": "x",
		"JWT_SECRET": strings.Repeat("s", 32), "RATE_LIMIT_ENABLED": "false"}
	for _, o := range cfgOverrides {
		for k, v := range o {
			vars[k] = v
		}
	}
	c, err := config.Load(config.LookupFromMap(vars))
	if err != nil {
		t.Fatal(err)
	}
	router, err := httpapi.NewRouter(httpapi.Deps{Config: c, Logger: testLogger(),
		Metrics: telemetry.NewMetrics(nil), Health: noHealth{}, Tokens: app.Tokens, API: app.Handlers})
	if err != nil {
		t.Fatal(err)
	}
	return &env{t: t, server: router, db: sharedDB, clock: clk, app: app, mail: mb}
}

type noHealth struct{}

func (noHealth) Readiness(context.Context) health.Report { return health.Report{} }

type resp struct {
	Status  int
	Body    map[string]any
	List    []any
	Cookies []*http.Cookie
}

func (r resp) code() string {
	if e, ok := r.Body["error"].(map[string]any); ok {
		return fmt.Sprint(e["code"])
	}
	return ""
}

func (e *env) call(method, path, token string, body any, cookies ...*http.Cookie) resp {
	e.t.Helper()
	var buf io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		buf = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, "/api/v1"+path, buf)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for _, c := range cookies {
		req.AddCookie(c)
	}
	w := httptest.NewRecorder()
	e.server.ServeHTTP(w, req)
	out := resp{Status: w.Code, Cookies: w.Result().Cookies()}
	raw := w.Body.Bytes()
	if len(raw) > 0 && raw[0] == '[' {
		_ = json.Unmarshal(raw, &out.List)
	} else {
		_ = json.Unmarshal(raw, &out.Body)
	}
	return out
}

func (e *env) must(r resp, status int) resp {
	e.t.Helper()
	if r.Status != status {
		e.t.Fatalf("status %d (esperado %d): %v %v", r.Status, status, r.Body, r.List)
	}
	return r
}

func str(m map[string]any, k string) string { return fmt.Sprint(m[k]) }

type user struct {
	ID, Email, Token string
	Cookie           *http.Cookie
}

// register cria a conta e confirma o e-mail (como a maioria dos fluxos exige).
func (e *env) register(role, name string) user {
	e.t.Helper()
	u := e.registerUnverified(role, name)
	e.must(e.call("POST", "/auth/verify-email", "", map[string]any{"token": e.lastToken(u.Email)}), 204)
	return e.refresh(u)
}

func (e *env) registerUnverified(role, name string) user {
	e.t.Helper()
	email := strings.ToLower(strings.ReplaceAll(name, " ", ".")) + "@exemplo.com"
	r := e.must(e.call("POST", "/auth/register", "", map[string]any{"name": name, "email": email,
		"password": "senha-segura-1", "role": role}), 201)
	return user{ID: str(r.Body["user"].(map[string]any), "id"), Email: email, Token: str(r.Body, "access_token"),
		Cookie: refreshCookie(r)}
}

// refresh renova a sessão (o access token passa a refletir e-mail verificado/MFA).
func (e *env) refresh(u user) user {
	e.t.Helper()
	r := e.must(e.call("POST", "/auth/refresh", "", nil, u.Cookie), 200)
	u.Token, u.Cookie = str(r.Body, "access_token"), refreshCookie(r)
	return u
}

func refreshCookie(r resp) *http.Cookie {
	for _, c := range r.Cookies {
		if c.Name == "we_refresh" {
			return c
		}
	}
	return nil
}

func (e *env) categoryID() string {
	r := e.must(e.call("GET", "/categories", e.register("freelancer", "Leitor Categorias").Token, nil), 200)
	return str(r.List[0].(map[string]any), "id")
}

type scenario struct {
	contractor, f1, f2 user
	establishment      string
	event              string
	opp                string
	start, end         time.Time
	category           string
}

// newScenario cria contratante, estabelecimento, evento (amanhã 22h–04h) e uma vaga.
func (e *env) newScenario(slots int) scenario {
	s := scenario{contractor: e.register("contractor", "Bar Exemplo"), f1: e.register("freelancer", "Ana Garcom"),
		f2: e.register("freelancer", "Bruno Bartender"), category: e.categoryID()}
	s.start = time.Now().UTC().Add(48 * time.Hour).Truncate(time.Hour)
	s.end = s.start.Add(6 * time.Hour)
	est := e.must(e.call("POST", "/establishments", s.contractor.Token, map[string]any{"name": "Bar Exemplo", "kind": "bar",
		"street": "Rua A", "number": "10", "city": "Belo Horizonte", "state": "MG", "zip_code": "30140-071"}), 201)
	s.establishment = str(est.Body, "id")
	ev := e.must(e.call("POST", "/events", s.contractor.Token, map[string]any{"establishment_id": s.establishment,
		"name": "Sexta Rock", "starts_at": s.start, "ends_at": s.end}), 201)
	s.event = str(ev.Body, "id")
	s.opp = e.newOpportunity(s, slots, s.start, s.end)
	return s
}

func (e *env) newOpportunity(s scenario, slots int, start, end time.Time) string {
	r := e.must(e.call("POST", "/opportunities", s.contractor.Token, map[string]any{"event_id": s.event,
		"category_id": s.category, "title": "Garçom para sexta", "description": "Atendimento de mesas", "slots": slots,
		"pay_amount_cents": 2500, "pay_type": "hourly", "starts_at": start, "ends_at": end}), 201)
	return str(r.Body, "id")
}

func (e *env) apply(f user, opp string) string {
	r := e.must(e.call("POST", "/opportunities/"+opp+"/applications", f.Token, map[string]any{"message": "Tenho experiência"}), 201)
	return str(r.Body, "id")
}

// ---------- autenticação ----------

func TestAuth_RegisterLoginRefreshRotationAndReuse(t *testing.T) {
	e := newEnv(t)
	u := e.register("freelancer", "Carla Teste")

	e.must(e.call("GET", "/me", u.Token, nil), 200)
	if r := e.call("POST", "/auth/login", "", map[string]any{"email": "carla.teste@exemplo.com", "password": "errada-123"}); r.code() != "INVALID_CREDENTIALS" {
		t.Errorf("senha errada: %v", r.Body)
	}
	if r := e.call("POST", "/auth/register", "", map[string]any{"name": "X", "email": "CARLA.TESTE@exemplo.com",
		"password": "senha-segura-1", "role": "freelancer"}); r.Status != 409 && r.Status != 422 {
		t.Errorf("e-mail duplicado (case-insensitive) deveria falhar: %d", r.Status)
	}
	if r := e.call("POST", "/auth/register", "", map[string]any{"name": "Root", "email": "root@exemplo.com",
		"password": "senha-segura-1", "role": "admin"}); r.Status != 422 {
		t.Errorf("ninguém se cadastra como admin: %d", r.Status)
	}

	// Rotação: o refresh devolve um cookie novo.
	r1 := e.must(e.call("POST", "/auth/refresh", "", nil, u.Cookie), 200)
	var rotated *http.Cookie
	for _, c := range r1.Cookies {
		if c.Name == "we_refresh" {
			rotated = c
		}
	}
	if rotated == nil || rotated.Value == u.Cookie.Value || !rotated.HttpOnly || rotated.SameSite != http.SameSiteStrictMode {
		t.Fatalf("cookie de refresh inválido: %+v", rotated)
	}
	// Reúso do token antigo = roubo: revoga a família inteira, inclusive o token novo.
	if r := e.call("POST", "/auth/refresh", "", nil, u.Cookie); r.Status != 401 {
		t.Errorf("reúso deveria ser recusado: %d", r.Status)
	}
	if r := e.call("POST", "/auth/refresh", "", nil, rotated); r.Status != 401 {
		t.Errorf("após reúso, o token novo também deve cair: %d", r.Status)
	}
	var reuseAudits int64
	e.db.Table("audit_logs").Where("action = 'refresh_token_reuse'").Count(&reuseAudits)
	if reuseAudits != 1 {
		t.Errorf("reúso deveria ser auditado, registros: %d", reuseAudits)
	}
}

func TestAuth_RBACAndAuthentication(t *testing.T) {
	e := newEnv(t)
	f := e.register("freelancer", "Freela RBAC")
	c := e.register("contractor", "Contratante RBAC")

	if r := e.call("GET", "/me", "", nil); r.Status != 401 {
		t.Errorf("sem token: %d", r.Status)
	}
	if r := e.call("GET", "/me", "token-invalido", nil); r.code() != "TOKEN_EXPIRED" {
		t.Errorf("token inválido: %v", r.Body)
	}
	if r := e.call("POST", "/events", f.Token, map[string]any{}); r.Status != 403 {
		t.Errorf("freelancer não cria evento: %d", r.Status)
	}
	if r := e.call("POST", "/opportunities", f.Token, map[string]any{}); r.Status != 403 {
		t.Errorf("apenas contratantes publicam oportunidades: %d", r.Status)
	}
	if r := e.call("PUT", "/me/skills", c.Token, []any{}); r.Status != 403 {
		t.Errorf("contratante não edita habilidades: %d", r.Status)
	}
	if r := e.call("GET", "/admin/users", c.Token, nil); r.Status != 403 {
		t.Errorf("só admin lista usuários: %d", r.Status)
	}
}

// ---------- regras de negócio ----------

func TestFlow_ApplyDuplicateSlotsAndFilled(t *testing.T) {
	e := newEnv(t)
	s := e.newScenario(1)

	a1 := e.apply(s.f1, s.opp)
	if r := e.call("POST", "/opportunities/"+s.opp+"/applications", s.f1.Token, map[string]any{}); r.code() != "ALREADY_APPLIED" {
		t.Errorf("candidatura duplicada: %v", r.Body)
	}
	a2 := e.apply(s.f2, s.opp)

	list := e.must(e.call("GET", "/opportunities/"+s.opp+"/applications", s.contractor.Token, nil), 200)
	if len(list.List) != 2 {
		t.Fatalf("contratante deveria ver 2 candidatos, viu %d", len(list.List))
	}

	e.must(e.call("POST", "/applications/"+a1+"/approve", s.contractor.Token, map[string]any{}), 200)
	opp := e.must(e.call("GET", "/opportunities/"+s.opp, s.contractor.Token, nil), 200).Body["opportunity"].(map[string]any)
	if opp["status"] != "filled" || opp["filled_slots"] != float64(1) {
		t.Errorf("vaga deveria ficar preenchida: %v", opp)
	}
	if r := e.call("POST", "/applications/"+a2+"/approve", s.contractor.Token, map[string]any{}); r.code() != "NO_SLOTS" {
		t.Errorf("não pode ultrapassar o número de vagas: %d %v", r.Status, r.Body)
	}
	if r := e.call("POST", "/opportunities/"+s.opp+"/applications", e.register("freelancer", "Tarde Demais").Token, map[string]any{}); r.code() != "OPPORTUNITY_NOT_OPEN" {
		t.Errorf("candidatura só com a vaga aberta: %v", r.Body)
	}
	search := e.must(e.call("GET", "/opportunities", s.f2.Token, nil), 200)
	if search.Body["total"] != float64(0) {
		t.Errorf("vaga preenchida não aparece na busca do freelancer: %v", search.Body)
	}

	// Freelancer aprovado vê o trabalho na agenda.
	sched := e.must(e.call("GET", "/schedule", s.f1.Token, nil), 200)
	if len(sched.List) != 1 || sched.List[0].(map[string]any)["event_name"] != "Sexta Rock" {
		t.Errorf("trabalho aprovado deveria estar na agenda: %v", sched.List)
	}
}

func TestFlow_ScheduleConflictIsBlocked(t *testing.T) {
	e := newEnv(t)
	s := e.newScenario(2)
	// Segunda vaga no mesmo evento, turno sobreposto (01h–05h).
	opp2 := e.newOpportunity(s, 2, s.start.Add(3*time.Hour), s.end.Add(time.Hour))

	app1 := e.apply(s.f1, s.opp)
	app2 := e.apply(s.f1, opp2) // ainda permitido: nenhum confirmado
	e.must(e.call("POST", "/applications/"+app1+"/approve", s.contractor.Token, map[string]any{}), 200)

	if r := e.call("POST", "/applications/"+app2+"/approve", s.contractor.Token, map[string]any{}); r.code() != "SCHEDULE_CONFLICT" {
		t.Errorf("aprovação conflitante: %v", r.Body)
	}
	opp3 := e.newOpportunity(s, 1, s.start.Add(time.Hour), s.start.Add(2*time.Hour))
	if r := e.call("POST", "/opportunities/"+opp3+"/applications", s.f1.Token, map[string]any{}); r.code() != "SCHEDULE_CONFLICT" {
		t.Errorf("candidatura conflitante com trabalho confirmado: %v", r.Body)
	}
	// Turno encostado (começa quando o outro termina) não conflita.
	opp4 := e.newOpportunity(s, 1, s.end, s.end.Add(2*time.Hour))
	e.apply(s.f1, opp4)
}

func TestFlow_ConcurrentApprovalsRespectSlots(t *testing.T) {
	e := newEnv(t)
	s := e.newScenario(1)
	var apps []string
	for i := range 5 {
		apps = append(apps, e.apply(e.register("freelancer", fmt.Sprintf("Concorrente %d", i)), s.opp))
	}
	var wg sync.WaitGroup
	results := make(chan int, len(apps))
	for _, a := range apps {
		wg.Add(1)
		go func(id string) {
			defer wg.Done()
			results <- e.call("POST", "/applications/"+id+"/approve", s.contractor.Token, map[string]any{}).Status
		}(a)
	}
	wg.Wait()
	close(results)
	ok := 0
	for st := range results {
		if st == 200 {
			ok++
		}
	}
	var workers int64
	e.db.Table("event_workers").Where("opportunity_id = ?", s.opp).Count(&workers)
	if ok != 1 || workers != 1 {
		t.Errorf("com 1 vaga e 5 aprovações simultâneas, só 1 pode passar (ok=%d, escalas=%d)", ok, workers)
	}
}

func TestFlow_OwnershipIsolation(t *testing.T) {
	e := newEnv(t)
	s := e.newScenario(1)
	other := e.register("contractor", "Concorrente")
	app := e.apply(s.f1, s.opp)

	checks := map[string]resp{
		"ver evento":        e.call("GET", "/events/"+s.event, other.Token, nil),
		"ver candidatos":    e.call("GET", "/opportunities/"+s.opp+"/applications", other.Token, nil),
		"aprovar":           e.call("POST", "/applications/"+app+"/approve", other.Token, map[string]any{}),
		"editar local":      e.call("PUT", "/establishments/"+s.establishment, other.Token, map[string]any{"name": "Hack", "kind": "bar", "street": "x", "city": "y", "state": "SP"}),
		"buscar vagas dele": e.call("GET", "/opportunities?establishment_id="+s.establishment, other.Token, nil),
	}
	for name, r := range checks {
		if r.Status != 404 {
			t.Errorf("%s: outro contratante deveria receber 404, recebeu %d", name, r.Status)
		}
	}
	if r := e.call("POST", "/applications/"+app+"/withdraw", s.f2.Token, nil); r.Status != 404 {
		t.Errorf("freelancer não retira candidatura alheia: %d", r.Status)
	}
}

func TestFlow_PrivacyOfContactData(t *testing.T) {
	e := newEnv(t)
	s := e.newScenario(1)
	stranger := e.register("contractor", "Desconhecido")

	if p := e.must(e.call("GET", "/freelancers/"+s.f1.ID, stranger.Token, nil), 200).Body; p["email"] != nil {
		t.Errorf("sem relação de trabalho o e-mail não pode aparecer: %v", p["email"])
	}
	e.apply(s.f1, s.opp)
	if p := e.must(e.call("GET", "/freelancers/"+s.f1.ID, s.contractor.Token, nil), 200).Body; p["email"] != "ana.garcom@exemplo.com" {
		t.Errorf("contratante com candidatura recebida deveria ver o contato: %v", p["email"])
	}
}

func TestFlow_AttendanceCompletionPaymentAndReviews(t *testing.T) {
	e := newEnv(t)
	s := e.newScenario(2)
	a1, a2 := e.apply(s.f1, s.opp), e.apply(s.f2, s.opp)
	w1 := str(e.must(e.call("POST", "/applications/"+a1+"/approve", s.contractor.Token, map[string]any{}), 200).Body, "id")
	w2 := str(e.must(e.call("POST", "/applications/"+a2+"/approve", s.contractor.Token, map[string]any{}), 200).Body, "id")

	// Check-in antes da janela é recusado.
	if r := e.call("POST", "/workers/"+w1+"/check-in", s.f1.Token, map[string]any{}); r.code() != "CHECK_IN_WINDOW" {
		t.Errorf("check-in 48h antes: %v", r.Body)
	}
	// Não pode avaliar antes de concluir.
	if r := e.call("POST", "/reviews", s.f1.Token, map[string]any{"worker_id": w1, "rating": 5}); r.code() != "WORK_NOT_COMPLETED" {
		t.Errorf("avaliação antecipada: %v", r.Body)
	}

	// Chega 25 min atrasada.
	e.clock.Set(s.start.Add(25 * time.Minute))
	att := e.must(e.call("POST", "/workers/"+w1+"/check-in", s.f1.Token, map[string]any{"latitude": -19.9, "longitude": -43.9}), 200).Body
	if att["status"] != "late" || att["late_minutes"] != float64(25) || att["method"] != "geolocation" {
		t.Errorf("presença com atraso: %v", att)
	}
	e.clock.Set(s.end)
	e.must(e.call("POST", "/workers/"+w1+"/check-out", s.f1.Token, nil), 200)
	// f2 não apareceu: contratante registra ausência.
	e.must(e.call("PUT", "/workers/"+w2+"/attendance", s.contractor.Token, map[string]any{"status": "absent", "notes": "não veio"}), 200)

	e.must(e.call("POST", "/events/"+s.event+"/complete", s.contractor.Token, nil), 200)
	roster := e.must(e.call("GET", "/events/"+s.event+"/roster", s.contractor.Token, nil), 200).List
	status := map[string]string{}
	for _, it := range roster {
		m := it.(map[string]any)
		status[str(m, "worker_id")] = str(m, "worker_status")
	}
	if status[w1] != "completed" || status[w2] != "no_show" {
		t.Errorf("status finais: %v", status)
	}

	// Avaliações: só quem participou de trabalho concluído, uma vez por direção.
	e.must(e.call("POST", "/reviews", s.f1.Token, map[string]any{"worker_id": w1, "rating": 4, "comment": "Bom lugar"}), 201)
	e.must(e.call("POST", "/reviews", s.contractor.Token, map[string]any{"worker_id": w1, "rating": 5}), 201)
	if r := e.call("POST", "/reviews", s.f1.Token, map[string]any{"worker_id": w1, "rating": 1}); r.code() != "ALREADY_REVIEWED" {
		t.Errorf("avaliação duplicada: %v", r.Body)
	}
	if r := e.call("POST", "/reviews", s.f2.Token, map[string]any{"worker_id": w1, "rating": 1}); r.code() != "NOT_PARTICIPANT" {
		t.Errorf("quem não participou não avalia: %v", r.Body)
	}
	if r := e.call("POST", "/reviews", s.f2.Token, map[string]any{"worker_id": w2, "rating": 1}); r.code() != "WORK_NOT_COMPLETED" {
		t.Errorf("ausente não avalia: %v", r.Body)
	}
	me := e.must(e.call("GET", "/me", s.f1.Token, nil), 200).Body["freelancer"].(map[string]any)
	if me["rating_avg"] != float64(5) || me["rating_count"] != float64(1) {
		t.Errorf("média do freelancer: %v", me)
	}

	// Pagamento vinculado ao trabalho; valor 0 = calculado (6h × R$25 = R$150).
	pay := e.must(e.call("POST", "/payments", s.contractor.Token, map[string]any{"worker_id": w1, "method": "pix"}), 201).Body
	if pay["amount_cents"] != float64(15000) || pay["status"] != "pending" {
		t.Errorf("pagamento calculado: %v", pay)
	}
	if r := e.call("POST", "/payments", s.contractor.Token, map[string]any{"worker_id": w2, "amount_cents": 100}); r.code() != "WORK_NOT_PAYABLE" {
		t.Errorf("ausente não recebe: %v", r.Body)
	}
	e.must(e.call("POST", "/payments/"+str(pay, "id")+"/pay", s.contractor.Token, map[string]any{}), 200)
	rep := e.must(e.call("GET", "/finance/report", s.f1.Token, nil), 200).Body
	if rep["paid_cents"] != float64(15000) || rep["pending_cents"] != float64(0) {
		t.Errorf("relatório do freelancer: %v", rep)
	}
	if rep2 := e.call("GET", "/finance/report", s.f2.Token, nil).Body; rep2["paid_cents"] != float64(0) {
		t.Errorf("freelancer não vê pagamentos de outros: %v", rep2)
	}

	var notes int64
	e.db.Table("notifications").Where("user_id = ? AND kind = 'payment_paid'", s.f1.ID).Count(&notes)
	if notes != 1 {
		t.Errorf("freelancer deveria ser notificado do pagamento: %d", notes)
	}
}

func TestFlow_CancelEventCascadesWithHistory(t *testing.T) {
	e := newEnv(t)
	s := e.newScenario(2)
	a1 := e.apply(s.f1, s.opp)
	e.apply(s.f2, s.opp)
	e.must(e.call("POST", "/applications/"+a1+"/approve", s.contractor.Token, map[string]any{}), 200)

	if r := e.call("POST", "/events/"+s.event+"/cancel", s.contractor.Token, map[string]any{"reason": ""}); r.Status != 422 {
		t.Errorf("cancelar exige motivo: %d", r.Status)
	}
	e.must(e.call("POST", "/events/"+s.event+"/cancel", s.contractor.Token, map[string]any{"reason": "Chuva forte prevista"}), 204)

	var counts struct{ Opp, Pending, Workers, Audits, Notes int64 }
	e.db.Table("opportunities").Where("event_id = ? AND status = 'cancelled'", s.event).Count(&counts.Opp)
	e.db.Table("applications").Where("status = 'pending'").Count(&counts.Pending)
	e.db.Table("event_workers").Where("status = 'cancelled' AND cancel_reason = 'Chuva forte prevista'").Count(&counts.Workers)
	e.db.Table("audit_logs").Where("action = 'event_cancelled'").Count(&counts.Audits)
	e.db.Table("notifications").Where("kind IN ('work_cancelled','opportunity_cancelled')").Count(&counts.Notes)
	if counts.Opp != 1 || counts.Pending != 0 || counts.Workers != 1 || counts.Audits != 1 || counts.Notes != 2 {
		t.Errorf("cascata do cancelamento: %+v", counts)
	}
	// Histórico preservado: nada foi apagado.
	var apps int64
	e.db.Table("applications").Count(&apps)
	if apps != 2 {
		t.Errorf("candidaturas devem continuar no histórico: %d", apps)
	}
}

func TestFlow_FreelancerCancelReopensSlot(t *testing.T) {
	e := newEnv(t)
	s := e.newScenario(1)
	a1 := e.apply(s.f1, s.opp)
	w1 := str(e.must(e.call("POST", "/applications/"+a1+"/approve", s.contractor.Token, map[string]any{}), 200).Body, "id")

	e.must(e.call("POST", "/workers/"+w1+"/cancel", s.f1.Token, map[string]any{"reason": "Fiquei doente"}), 204)
	opp := e.must(e.call("GET", "/opportunities/"+s.opp, s.contractor.Token, nil), 200).Body["opportunity"].(map[string]any)
	if opp["status"] != "open" || opp["filled_slots"] != float64(0) {
		t.Errorf("vaga liberada deveria reabrir: %v", opp)
	}
	e.apply(s.f2, s.opp)

	// A menos de 12h do turno, o freelancer não desiste pelo sistema.
	a2 := str(e.must(e.call("GET", "/opportunities/"+s.opp+"/applications?status=pending", s.contractor.Token, nil), 200).List[0].(map[string]any), "id")
	w2 := str(e.must(e.call("POST", "/applications/"+a2+"/approve", s.contractor.Token, map[string]any{}), 200).Body, "id")
	e.clock.Set(s.start.Add(-6 * time.Hour))
	if r := e.call("POST", "/workers/"+w2+"/cancel", s.f2.Token, map[string]any{"reason": "Imprevisto"}); r.code() != "CANCEL_TOO_LATE" {
		t.Errorf("desistência em cima da hora: %v", r.Body)
	}
}

func TestFlow_ValidationAndAvailabilitySearch(t *testing.T) {
	e := newEnv(t)
	s := e.newScenario(1)

	if r := e.call("POST", "/opportunities", s.contractor.Token, map[string]any{"event_id": s.event, "category_id": s.category,
		"title": "Prazo errado", "description": "x", "slots": 1, "pay_amount_cents": 100, "pay_type": "fixed",
		"application_deadline": s.start.Add(time.Hour)}); r.Status != 422 {
		t.Errorf("prazo após o início: %d %v", r.Status, r.Body)
	}

	// Disponibilidade: f1 tem uma janela que cobre exatamente o turno (horário local),
	// f2 só no dia seguinte. Calculado a partir do turno para não depender da hora do teste.
	localStart, localEnd := s.start.In(mustLoc()), s.end.In(mustLoc())
	weekday := int(localStart.Weekday())
	e.must(e.call("PUT", "/me/availability", s.f1.Token, []map[string]any{
		{"weekday": weekday, "start_time": localStart.Format("15:04"), "end_time": localEnd.Format("15:04")}}), 204)
	e.must(e.call("PUT", "/me/availability", s.f2.Token, []map[string]any{
		{"weekday": (weekday + 1) % 7, "start_time": "08:00", "end_time": "12:00"}}), 204)
	if r := e.must(e.call("GET", "/opportunities?fits_availability=true", s.f1.Token, nil), 200); r.Body["total"] != float64(1) {
		t.Errorf("f1 está disponível: %v", r.Body)
	}
	if r := e.must(e.call("GET", "/opportunities?fits_availability=true", s.f2.Token, nil), 200); r.Body["total"] != float64(0) {
		t.Errorf("f2 não está disponível: %v", r.Body)
	}
	if r := e.must(e.call("GET", "/opportunities?state=SP", s.f1.Token, nil), 200); r.Body["total"] != float64(0) {
		t.Errorf("filtro por UF: %v", r.Body)
	}
}

func TestAdmin_SuspendUserAndDashboards(t *testing.T) {
	e := newEnv(t)
	if err := e.app.EnsureAdmin(context.Background(), slog.New(slog.DiscardHandler), "admin@exemplo.com", "Admin", "senha-admin-1"); err != nil {
		t.Fatal(err)
	}
	admin := e.must(e.call("POST", "/auth/login", "", map[string]any{"email": "admin@exemplo.com", "password": "senha-admin-1"}), 200)
	token := str(admin.Body, "access_token")
	f := e.register("freelancer", "Para Suspender")

	e.must(e.call("POST", "/admin/users/"+f.ID+"/status", token, map[string]any{"status": "suspended", "reason": "Fraude detectada"}), 200)
	if r := e.call("POST", "/auth/login", "", map[string]any{"email": "para.suspender@exemplo.com", "password": "senha-segura-1"}); r.code() != "USER_SUSPENDED" {
		t.Errorf("usuário suspenso não entra: %v", r.Body)
	}
	if r := e.call("POST", "/auth/refresh", "", nil, f.Cookie); r.Status != 401 {
		t.Errorf("suspensão derruba as sessões: %d", r.Status)
	}

	dash := e.must(e.call("GET", "/dashboard", token, nil), 200).Body
	if dash["role"] != "admin" || len(dash["growth"].([]any)) != 12 {
		t.Errorf("painel admin: %v", dash)
	}
	cat := e.must(e.call("POST", "/admin/categories", token, map[string]any{"name": "Sommelier"}), 201).Body
	if cat["slug"] != "sommelier" {
		t.Errorf("categoria criada: %v", cat)
	}
}

func mustLoc() *time.Location {
	l, _ := time.LoadLocation("America/Sao_Paulo")
	return l
}

// testLogger: TEST_LOG=1 mostra os logs da API (útil para depurar um 500).
func testLogger() *slog.Logger {
	if os.Getenv("TEST_LOG") == "1" {
		return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))
	}
	return slog.New(slog.DiscardHandler)
}

func TestEvents_ListIsScopedAndPaginated(t *testing.T) {
	e := newEnv(t)
	s := e.newScenario(1)
	other := e.register("contractor", "Outro Bar Lista")

	r := e.must(e.call("GET", "/events?limit=10", s.contractor.Token, nil), 200).Body
	if r["total"] != float64(1) || len(r["items"].([]any)) != 1 {
		t.Fatalf("lista do contratante: %v", r)
	}
	r = e.must(e.call("GET", "/events?establishment_id="+s.establishment, s.contractor.Token, nil), 200).Body
	if r["total"] != float64(1) {
		t.Errorf("filtro por estabelecimento: %v", r)
	}
	if r := e.must(e.call("GET", "/events", other.Token, nil), 200).Body; r["total"] != float64(0) {
		t.Errorf("outro contratante não vê eventos alheios: %v", r)
	}

	// Resumo da equipe: posições, preenchidas e candidaturas esperando decisão.
	e.must(e.call("POST", "/opportunities/"+s.opp+"/applications", s.f1.Token, map[string]any{}), 201)
	item := e.must(e.call("GET", "/events?when=upcoming", s.contractor.Token, nil), 200).Body["items"].([]any)[0].(map[string]any)
	if item["slots"] != float64(1) || item["filled_slots"] != float64(0) || item["pending_applications"] != float64(1) ||
		item["establishment_name"] == "" {
		t.Errorf("resumo do evento: %v", item)
	}
	if r := e.must(e.call("GET", "/events?when=past", s.contractor.Token, nil), 200).Body; r["total"] != float64(0) {
		t.Errorf("evento futuro não aparece em 'past': %v", r)
	}
	if r := e.call("GET", "/events?when=ontem", s.contractor.Token, nil); r.Status != 422 {
		t.Errorf("filtro inválido: %d", r.Status)
	}
}
