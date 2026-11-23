package security

import (
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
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

	raw, err := iss.Issue(id, "freelancer", now)
	if err != nil {
		t.Fatal(err)
	}
	gotID, role, err := iss.Parse(raw)
	if err != nil || gotID != id || role != "freelancer" {
		t.Fatalf("parse = %v %v %v", gotID, role, err)
	}

	expired, _ := iss.Issue(id, "freelancer", now.Add(-time.Hour))
	if _, _, err := iss.Parse(expired); err == nil {
		t.Error("token expirado deveria ser recusado")
	}
}

func TestTokenRejectsTamperingAndAlgSwap(t *testing.T) {
	iss := NewTokenIssuer(strings.Repeat("k", 32), time.Minute)
	other := NewTokenIssuer(strings.Repeat("x", 32), time.Minute)
	forged, _ := other.Issue(uuid.New(), "admin", time.Now())
	if _, _, err := iss.Parse(forged); err == nil {
		t.Error("token assinado com outra chave deveria ser recusado")
	}

	none := jwt.NewWithClaims(jwt.SigningMethodNone, Claims{Role: "admin", RegisteredClaims: jwt.RegisteredClaims{
		Subject: uuid.NewString(), Issuer: "workevent", ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
	}})
	raw, _ := none.SignedString(jwt.UnsafeAllowNoneSignatureType)
	if _, _, err := iss.Parse(raw); err == nil {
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
