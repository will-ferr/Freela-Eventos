package security

import (
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/will-ferr/Freela-Eventos/backend/internal/domain/shared"
)

func TestPasswordHasher(t *testing.T) {
	h := NewTestHasher()
	hash, err := h.Hash("senha-forte-1")
	if err != nil || !strings.HasPrefix(hash, "$2a$") {
		t.Fatalf("hash bcrypt inválido: %v %q", err, hash)
	}
	if !h.Compare(hash, "senha-forte-1") || h.Compare(hash, "outra-senha-1") {
		t.Error("comparação de senha incorreta")
	}
}

func TestTokenRoundTripAndExpiry(t *testing.T) {
	iss := NewTokenIssuer(strings.Repeat("k", 32), 15*time.Minute)
	id := uuid.New()
	now := time.Now()

	raw, err := iss.Issue(shared.Actor{UserID: id, Role: "freelancer", EmailVerified: true, MFA: true}, now)
	if err != nil {
		t.Fatal(err)
	}
	a, err := iss.Parse(raw)
	if err != nil || a.UserID != id || a.Role != "freelancer" || !a.EmailVerified || !a.MFA {
		t.Fatalf("parse = %+v %v", a, err)
	}

	expired, _ := iss.Issue(shared.Actor{UserID: id, Role: "freelancer"}, now.Add(-time.Hour))
	if _, err := iss.Parse(expired); err == nil {
		t.Error("token expirado deveria ser recusado")
	}
}

func TestStreamTicketIsNotAnAccessToken(t *testing.T) {
	iss := NewTokenIssuer(strings.Repeat("k", 32), 15*time.Minute)
	actor := shared.Actor{UserID: uuid.New(), Role: "freelancer"}
	ticket, _ := iss.IssueStreamTicket(actor, time.Now())
	access, _ := iss.Issue(shared.Actor{UserID: actor.UserID, Role: actor.Role}, time.Now())

	if _, err := iss.Parse(ticket); err == nil {
		t.Error("ticket de stream não pode ser usado como access token")
	}
	if _, err := iss.ParseStreamTicket(access); err == nil {
		t.Error("access token não pode abrir o stream (audiences separadas)")
	}
	if a, err := iss.ParseStreamTicket(ticket); err != nil || a.UserID != actor.UserID {
		t.Errorf("ticket válido recusado: %v", err)
	}
	old, _ := iss.IssueStreamTicket(actor, time.Now().Add(-2*time.Minute))
	if _, err := iss.ParseStreamTicket(old); err == nil {
		t.Error("ticket vale só 1 minuto")
	}
}

func TestTokenRejectsTamperingAndAlgSwap(t *testing.T) {
	iss := NewTokenIssuer(strings.Repeat("k", 32), time.Minute)
	other := NewTokenIssuer(strings.Repeat("x", 32), time.Minute)
	forged, _ := other.Issue(shared.Actor{UserID: uuid.New(), Role: "admin"}, time.Now())
	if _, err := iss.Parse(forged); err == nil {
		t.Error("token assinado com outra chave deveria ser recusado")
	}

	none := jwt.NewWithClaims(jwt.SigningMethodNone, Claims{Role: "admin", RegisteredClaims: jwt.RegisteredClaims{
		Subject: uuid.NewString(), Issuer: "workevent", Audience: jwt.ClaimStrings{"api"}, ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
	}})
	raw, _ := none.SignedString(jwt.UnsafeAllowNoneSignatureType)
	if _, err := iss.Parse(raw); err == nil {
		t.Error("alg=none deveria ser recusado")
	}
}

func TestRefreshTokenIsRandomAndHashed(t *testing.T) {
	a, ha, _ := NewRefreshToken()
	b, _, _ := NewRefreshToken()
	if a == b || len(a) < 40 {
		t.Error("refresh tokens devem ser longos e aleatórios")
	}
	if ha == a || HashToken(a) != ha {
		t.Error("o banco deve guardar só o hash")
	}
}
