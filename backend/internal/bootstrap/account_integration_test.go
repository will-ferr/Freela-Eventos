//go:build integration

package bootstrap_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// ---------- verificação de e-mail ----------

func TestAccount_EmailVerificationGatesPublishingAndApplying(t *testing.T) {
	e := newEnv(t)
	c := e.registerUnverified("contractor", "Bar Sem Verificar")
	f := e.registerUnverified("freelancer", "Freela Sem Verificar")

	me := e.must(e.call("GET", "/me", c.Token, nil), 200).Body["user"].(map[string]any)
	if me["email_verified"] != false {
		t.Fatalf("conta nova não deveria estar verificada: %v", me)
	}
	if n := len(e.mail.to(c.Email)); n != 1 || !strings.Contains(e.mail.to(c.Email)[0].HTML, "http://app.teste/verificar-email?token=") {
		t.Fatalf("e-mail de verificação não enviado corretamente (%d)", n)
	}

	// Sem verificar: cadastra estabelecimento e evento, mas não publica vaga.
	est := e.must(e.call("POST", "/establishments", c.Token, map[string]any{"name": "Bar Novo", "kind": "bar",
		"street": "Rua A", "city": "Recife", "state": "PE"}), 201).Body["id"]
	start := e.clock.Now().Add(48 * time.Hour).Truncate(time.Hour)
	ev := e.must(e.call("POST", "/events", c.Token, map[string]any{"establishment_id": est, "name": "Show",
		"starts_at": start, "ends_at": start.Add(5 * time.Hour)}), 201).Body["id"]
	opp := map[string]any{"event_id": ev, "category_id": e.categoryID(), "title": "Garçom", "description": "Mesas",
		"slots": 1, "pay_amount_cents": 2000, "pay_type": "hourly"}
	if r := e.call("POST", "/opportunities", c.Token, opp); r.Status != 403 || r.code() != "EMAIL_NOT_VERIFIED" {
		t.Fatalf("publicar sem e-mail confirmado: %d %v", r.Status, r.Body)
	}

	// Reenvio: limite de 1 por minuto; o link antigo deixa de valer.
	oldToken := e.lastToken(c.Email)
	if r := e.call("POST", "/me/verify-email/resend", c.Token, nil); r.code() != "TRY_LATER" {
		t.Errorf("reenvio imediato deveria esperar: %v", r.Body)
	}
	e.clock.Set(e.clock.Now().Add(2 * time.Minute))
	e.must(e.call("POST", "/me/verify-email/resend", c.Token, nil), 204)
	if r := e.call("POST", "/auth/verify-email", "", map[string]any{"token": oldToken}); r.code() != "TOKEN_INVALID" {
		t.Errorf("link antigo deveria ter sido invalidado: %v", r.Body)
	}
	e.must(e.call("POST", "/auth/verify-email", "", map[string]any{"token": e.lastToken(c.Email)}), 204)
	if r := e.call("POST", "/auth/verify-email", "", map[string]any{"token": e.lastToken(c.Email)}); r.code() != "TOKEN_INVALID" {
		t.Errorf("link é de uso único: %v", r.Body)
	}

	// O access token antigo ainda diz "não verificado"; após o refresh, publica.
	c = e.refresh(c)
	oppID := e.must(e.call("POST", "/opportunities", c.Token, opp), 201).Body["id"]
	if r := e.call("POST", "/opportunities/"+oppID.(string)+"/applications", f.Token, map[string]any{}); r.code() != "EMAIL_NOT_VERIFIED" {
		t.Errorf("candidatar-se sem e-mail confirmado: %v", r.Body)
	}
	if r := e.call("POST", "/me/verify-email/resend", c.Token, nil); r.code() != "EMAIL_ALREADY_VERIFIED" {
		t.Errorf("reenvio para conta verificada: %v", r.Body)
	}
}

// ---------- redefinição de senha ----------

func TestAccount_PasswordResetFlow(t *testing.T) {
	e := newEnv(t)
	u := e.register("freelancer", "Dora Esquecida")
	before := len(e.mail.to(u.Email))

	// Não revela se a conta existe.
	e.must(e.call("POST", "/auth/forgot-password", "", map[string]any{"email": "ninguem@exemplo.com"}), 204)
	e.must(e.call("POST", "/auth/forgot-password", "", map[string]any{"email": "  DORA.ESQUECIDA@exemplo.com "}), 204)
	if len(e.mail.to(u.Email)) != before+1 {
		t.Fatal("e-mail de redefinição não enviado")
	}
	token := e.lastToken(u.Email)
	// Novo pedido em menos de 1 minuto: mesma resposta, sem novo e-mail.
	e.must(e.call("POST", "/auth/forgot-password", "", map[string]any{"email": u.Email}), 204)
	if len(e.mail.to(u.Email)) != before+1 {
		t.Error("limite de 1 e-mail por minuto não respeitado")
	}

	if r := e.call("POST", "/auth/reset-password", "", map[string]any{"token": token, "password": "fraca"}); r.Status != 422 {
		t.Errorf("senha fraca: %d", r.Status)
	}
	e.must(e.call("POST", "/auth/reset-password", "", map[string]any{"token": token, "password": "nova-senha-9"}), 204)
	if r := e.call("POST", "/auth/reset-password", "", map[string]any{"token": token, "password": "outra-senha-9"}); r.code() != "TOKEN_INVALID" {
		t.Errorf("token de uso único: %v", r.Body)
	}
	if r := e.call("POST", "/auth/refresh", "", nil, u.Cookie); r.Status != 401 {
		t.Errorf("sessões antigas devem cair após redefinir: %d", r.Status)
	}
	if r := e.call("POST", "/auth/login", "", map[string]any{"email": u.Email, "password": "senha-segura-1"}); r.Status != 401 {
		t.Errorf("senha antiga não pode mais entrar: %d", r.Status)
	}
	e.must(e.call("POST", "/auth/login", "", map[string]any{"email": u.Email, "password": "nova-senha-9"}), 200)

	// Link expira em 1 hora.
	e.clock.Set(e.clock.Now().Add(2 * time.Minute))
	e.must(e.call("POST", "/auth/forgot-password", "", map[string]any{"email": u.Email}), 204)
	expired := e.lastToken(u.Email)
	e.clock.Set(e.clock.Now().Add(61 * time.Minute))
	if r := e.call("POST", "/auth/reset-password", "", map[string]any{"token": expired, "password": "nova-senha-10"}); r.code() != "TOKEN_INVALID" {
		t.Errorf("link expirado: %v", r.Body)
	}
}

// ---------- verificação em duas etapas ----------

func (e *env) totpCode(secret string, at time.Time) string {
	e.t.Helper()
	code, err := e.app.TOTP.Code(secret, e.app.TOTP.Counter(at))
	if err != nil {
		e.t.Fatal(err)
	}
	return code
}

func TestAccount_MFAEnrollLoginRecoveryAndReplay(t *testing.T) {
	e := newEnv(t)
	u := e.register("contractor", "Eva Segura")

	if r := e.call("POST", "/me/mfa/setup", u.Token, map[string]any{"password": "errada-123"}); r.Status != 422 {
		t.Errorf("setup exige a senha: %d", r.Status)
	}
	if r := e.call("POST", "/me/mfa/enable", u.Token, map[string]any{"code": "123456"}); r.code() != "MFA_NOT_STARTED" {
		t.Errorf("ativar sem setup: %v", r.Body)
	}
	setup := e.must(e.call("POST", "/me/mfa/setup", u.Token, map[string]any{"password": "senha-segura-1"}), 200).Body
	secret := str(setup, "secret")
	if !strings.HasPrefix(str(setup, "otpauth_uri"), "otpauth://totp/WorkEvent:") {
		t.Errorf("uri: %v", setup)
	}
	var stored string
	e.db.Table("users").Select("totp_secret").Where("id = ?", u.ID).Scan(&stored)
	if stored == "" || stored == secret {
		t.Fatal("o segredo deve ser guardado cifrado")
	}
	if r := e.call("POST", "/me/mfa/enable", u.Token, map[string]any{"code": "000000"}); r.code() != "MFA_INVALID" {
		t.Errorf("código errado: %v", r.Body)
	}
	now := e.clock.Now()
	enabled := e.must(e.call("POST", "/me/mfa/enable", u.Token, map[string]any{"code": e.totpCode(secret, now)}), 200).Body
	codes := enabled["recovery_codes"].([]any)
	if len(codes) != 10 {
		t.Fatalf("esperados 10 códigos de recuperação: %v", codes)
	}
	if r := e.call("POST", "/auth/refresh", "", nil, u.Cookie); r.Status != 401 {
		t.Errorf("ativar MFA encerra as outras sessões: %d", r.Status)
	}
	me := e.must(e.call("GET", "/me", str(enabled, "access_token"), nil), 200).Body
	if me["user"].(map[string]any)["mfa_enabled"] != true || me["recovery_codes_left"] != float64(10) {
		t.Errorf("me após ativar: %v", me)
	}

	login := func() string {
		r := e.must(e.call("POST", "/auth/login", "", map[string]any{"email": u.Email, "password": "senha-segura-1"}), 200)
		if r.Body["mfa_required"] != true || r.Body["access_token"] != nil || refreshCookie(r) != nil {
			t.Fatalf("login com MFA não pode abrir sessão direto: %v", r.Body)
		}
		return str(r.Body, "mfa_token")
	}

	// O mesmo código (mesma janela de 30 s) não serve duas vezes.
	ch := login()
	if r := e.call("POST", "/auth/mfa", "", map[string]any{"mfa_token": ch, "code": e.totpCode(secret, now)}); r.code() != "MFA_INVALID" {
		t.Errorf("replay do código: %v", r.Body)
	}
	e.clock.Set(now.Add(30 * time.Second))
	sess := e.must(e.call("POST", "/auth/mfa", "", map[string]any{"mfa_token": ch,
		"code": e.totpCode(secret, e.clock.Now())}), 200)
	if refreshCookie(sess) == nil {
		t.Fatal("sessão não criada")
	}
	if r := e.call("POST", "/auth/mfa", "", map[string]any{"mfa_token": ch, "code": "123456"}); r.code() != "MFA_CHALLENGE_EXPIRED" {
		t.Errorf("desafio é de uso único: %v", r.Body)
	}

	// Código de recuperação: aceito uma vez, com ou sem hífen.
	rc := strings.ToLower(strings.ReplaceAll(codes[0].(string), "-", ""))
	e.must(e.call("POST", "/auth/mfa", "", map[string]any{"mfa_token": login(), "code": rc}), 200)
	if r := e.call("POST", "/auth/mfa", "", map[string]any{"mfa_token": login(), "code": codes[0]}); r.code() != "MFA_INVALID" {
		t.Errorf("código de recuperação reutilizado: %v", r.Body)
	}

	// Desafio expira em 5 minutos.
	old := login()
	e.clock.Set(e.clock.Now().Add(6 * time.Minute))
	if r := e.call("POST", "/auth/mfa", "", map[string]any{"mfa_token": old, "code": e.totpCode(secret, e.clock.Now())}); r.code() != "MFA_CHALLENGE_EXPIRED" {
		t.Errorf("desafio expirado: %v", r.Body)
	}

	// Desativar exige senha + código.
	token := str(sess.Body, "access_token")
	e.clock.Set(e.clock.Now().Add(time.Minute))
	if r := e.call("POST", "/me/mfa/disable", token, map[string]any{"password": "errada-1", "code": e.totpCode(secret, e.clock.Now())}); r.Status != 422 {
		t.Errorf("desativar com senha errada: %d", r.Status)
	}
	e.must(e.call("POST", "/me/mfa/disable", token, map[string]any{"password": "senha-segura-1",
		"code": e.totpCode(secret, e.clock.Now())}), 204)
	r := e.must(e.call("POST", "/auth/login", "", map[string]any{"email": u.Email, "password": "senha-segura-1"}), 200)
	if r.Body["access_token"] == nil {
		t.Error("sem MFA, o login volta a ser direto")
	}
}

func TestAccount_AdminAreaRequiresMFAWhenConfigured(t *testing.T) {
	e := newEnv(t, map[string]string{"MFA_REQUIRED_ADMIN": "true"})
	if err := e.app.EnsureAdmin(context.Background(), testLogger(), "admin@exemplo.com", "Admin", "senha-admin-1"); err != nil {
		t.Fatal(err)
	}
	r := e.must(e.call("POST", "/auth/login", "", map[string]any{"email": "admin@exemplo.com", "password": "senha-admin-1"}), 200)
	token := str(r.Body, "access_token")
	if r := e.call("GET", "/admin/users", token, nil); r.code() != "MFA_SETUP_REQUIRED" {
		t.Fatalf("admin sem MFA não acessa a administração: %v", r.Body)
	}
	e.must(e.call("GET", "/me", token, nil), 200) // o resto da conta funciona (para poder ativar)
	secret := str(e.must(e.call("POST", "/me/mfa/setup", token, map[string]any{"password": "senha-admin-1"}), 200).Body, "secret")
	enabled := e.must(e.call("POST", "/me/mfa/enable", token, map[string]any{"code": e.totpCode(secret, e.clock.Now())}), 200)
	e.must(e.call("GET", "/admin/users", str(enabled.Body, "access_token"), nil), 200)
	// O refresh preserva o segundo fator da sessão.
	refreshed := e.must(e.call("POST", "/auth/refresh", "", nil, refreshCookie(enabled)), 200)
	e.must(e.call("GET", "/admin/users", str(refreshed.Body, "access_token"), nil), 200)
}

// ---------- foto de perfil ----------

func (e *env) upload(token string, data []byte) resp {
	e.t.Helper()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	part, _ := w.CreateFormFile("photo", "foto.png")
	_, _ = part.Write(data)
	_ = w.Close()
	req := httptest.NewRequest("PUT", "/api/v1/me/photo", &body)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	e.server.ServeHTTP(rec, req)
	out := resp{Status: rec.Code}
	_ = json.Unmarshal(rec.Body.Bytes(), &out.Body)
	return out
}

func TestAccount_PhotoUploadNormalizesAndServes(t *testing.T) {
	e := newEnv(t)
	f := e.register("freelancer", "Fabi Foto")
	c := e.register("contractor", "Bar Foto")

	var img bytes.Buffer
	_ = png.Encode(&img, image.NewRGBA(image.Rect(0, 0, 900, 600)))

	if r := e.upload(c.Token, img.Bytes()); r.Status != 403 {
		t.Errorf("contratante não tem foto de perfil: %d", r.Status)
	}
	if r := e.upload(f.Token, []byte("<script>alert(1)</script>")); r.code() != "INVALID_IMAGE" {
		t.Errorf("arquivo que não é imagem: %v", r.Body)
	}
	r := e.upload(f.Token, img.Bytes())
	if r.Status != 200 {
		t.Fatalf("upload: %d %v", r.Status, r.Body)
	}
	url := str(r.Body["freelancer"].(map[string]any), "photo_url")
	if !strings.HasPrefix(url, "/api/v1/files/photos/") {
		t.Fatalf("photo_url: %s", url)
	}
	get := httptest.NewRecorder()
	e.server.ServeHTTP(get, httptest.NewRequest("GET", url, nil))
	if get.Code != 200 || get.Header().Get("Content-Type") != "image/jpeg" {
		t.Fatalf("servir foto: %d %s", get.Code, get.Header().Get("Content-Type"))
	}
	if cfg, format, err := image.DecodeConfig(get.Body); err != nil || format != "jpeg" || cfg.Width != 512 {
		t.Errorf("foto normalizada: %v %s %d", err, format, cfg.Width)
	}

	// Trocar a foto apaga a anterior.
	second := str(e.upload(f.Token, img.Bytes()).Body["freelancer"].(map[string]any), "photo_url")
	old := httptest.NewRecorder()
	e.server.ServeHTTP(old, httptest.NewRequest("GET", url, nil))
	if second == url || old.Code != 404 {
		t.Errorf("foto antiga deveria ter sido removida: %d", old.Code)
	}
	gone := e.must(e.call("DELETE", "/me/photo", f.Token, nil), 200).Body
	if str(gone["freelancer"].(map[string]any), "photo_url") != "" {
		t.Error("remover foto")
	}
	bad := httptest.NewRecorder()
	e.server.ServeHTTP(bad, httptest.NewRequest("GET", "/api/v1/files/photos/..%2F..%2Fetc%2Fpasswd", nil))
	if bad.Code != 404 {
		t.Errorf("path traversal: %d", bad.Code)
	}
}

// ---------- notificações em tempo real ----------

func TestStream_DeliversNotificationsInRealTime(t *testing.T) {
	e := newEnv(t)
	s := e.newScenario(1)
	srv := httptest.NewServer(e.server)
	defer srv.Close()

	if r := e.call("GET", "/notifications/stream?ticket="+s.contractor.Token, "", nil); r.Status != 401 {
		t.Errorf("access token não abre o stream: %d", r.Status)
	}
	ticket := str(e.must(e.call("POST", "/notifications/stream-ticket", s.contractor.Token, nil), 200).Body, "ticket")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", srv.URL+"/api/v1/notifications/stream?ticket="+ticket, nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != 200 || res.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("stream: %d %s", res.StatusCode, res.Header.Get("Content-Type"))
	}
	events := make(chan [2]string, 4)
	go func() {
		sc := bufio.NewScanner(res.Body)
		var name string
		for sc.Scan() {
			line := sc.Text()
			if v, ok := strings.CutPrefix(line, "event: "); ok {
				name = v
			} else if v, ok := strings.CutPrefix(line, "data: "); ok {
				events <- [2]string{name, v}
			}
		}
	}()
	next := func() [2]string {
		select {
		case ev := <-events:
			return ev
		case <-ctx.Done():
			t.Fatal("evento não chegou")
			return [2]string{}
		}
	}
	if ev := next(); ev[0] != "ready" {
		t.Fatalf("primeiro evento: %v", ev)
	}

	// A candidatura gera notificação para o contratante, entregue na hora.
	e.must(e.call("POST", "/opportunities/"+s.opp+"/applications", s.f1.Token, map[string]any{"message": "Oi"}), 201)
	ev := next()
	var payload struct {
		Notification struct {
			Title string `json:"title"`
			Link  string `json:"link"`
		} `json:"notification"`
		Unread int `json:"unread"`
	}
	if ev[0] != "notification" || json.Unmarshal([]byte(ev[1]), &payload) != nil || payload.Unread != 1 ||
		!strings.Contains(payload.Notification.Link, s.opp) {
		t.Errorf("notificação em tempo real: %v", ev)
	}
}
