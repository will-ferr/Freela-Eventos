package security

import (
	"encoding/base32"
	"strings"
	"testing"
	"time"
)

// Vetores da RFC 6238 (apêndice B), segredo ASCII "12345678901234567890", SHA1;
// a RFC usa 8 dígitos, aqui comparamos os 6 últimos.
func TestTOTP_RFC6238Vectors(t *testing.T) {
	secret := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString([]byte("12345678901234567890"))
	totp := NewTOTP("WorkEvent")
	cases := map[int64]string{59: "287082", 1111111109: "081804", 1234567890: "005924", 2000000000: "279037"}
	for ts, want := range cases {
		got, err := totp.Code(secret, totp.Counter(time.Unix(ts, 0)))
		if err != nil || got != want {
			t.Errorf("t=%d: %s (esperado %s) %v", ts, got, want, err)
		}
	}
}

func TestTOTP_VerifyWindowAndReplay(t *testing.T) {
	totp := NewTOTP("WorkEvent")
	secret, _ := totp.NewSecret()
	now := time.Unix(1_800_000_000, 0)
	code, _ := totp.Code(secret, totp.Counter(now))

	counter, ok := totp.Verify(secret, code, now, 0)
	if !ok {
		t.Fatal("código atual recusado")
	}
	if _, ok := totp.Verify(secret, code, now, counter); ok {
		t.Error("o mesmo código não pode ser usado duas vezes")
	}
	if _, ok := totp.Verify(secret, code, now.Add(30*time.Second), 0); !ok {
		t.Error("deveria tolerar uma janela de atraso do relógio")
	}
	if _, ok := totp.Verify(secret, code, now.Add(2*time.Minute), 0); ok {
		t.Error("código antigo deveria expirar")
	}
	if _, ok := totp.Verify(secret, "12345", now, 0); ok {
		t.Error("formato inválido")
	}
	uri := totp.URI(secret, "ana@x.com")
	if !strings.HasPrefix(uri, "otpauth://totp/WorkEvent:ana@x.com?") || !strings.Contains(uri, "secret="+secret) {
		t.Errorf("URI: %s", uri)
	}
}

func TestCipher_RoundTripAndTamper(t *testing.T) {
	c, err := NewCipher(strings.Repeat("k", 32))
	if err != nil {
		t.Fatal(err)
	}
	a, _ := c.Seal("segredo")
	b, _ := c.Seal("segredo")
	if a == b {
		t.Error("nonce aleatório: duas cifragens devem diferir")
	}
	if got, err := c.Open(a); err != nil || got != "segredo" {
		t.Errorf("open = %q %v", got, err)
	}
	other, _ := NewCipher(strings.Repeat("x", 32))
	if _, err := other.Open(a); err == nil {
		t.Error("chave errada deveria falhar")
	}
	if _, err := NewCipher("curta"); err == nil {
		t.Error("chave curta deveria ser recusada")
	}
}

func TestRecoveryCodes(t *testing.T) {
	a, _ := NewRecoveryCode()
	b, _ := NewRecoveryCode()
	if a == b || len(a) != 9 || a[4] != '-' {
		t.Errorf("códigos: %s %s", a, b)
	}
	if NormalizeRecoveryCode(strings.ToLower(strings.ReplaceAll(a, "-", ""))) != a {
		t.Error("normalização deveria aceitar sem hífen e minúsculas")
	}
}
