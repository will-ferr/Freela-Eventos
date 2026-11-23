package security

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" //nolint:gosec // RFC 6238 usa HMAC-SHA1; é o que os apps autenticadores suportam
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// TOTP implementa códigos de 6 dígitos a cada 30 s (RFC 6238), compatível com
// Google Authenticator, Authy, 1Password etc.
type TOTP struct {
	Issuer string
	Period int64 // segundos
	Skew   int64 // janelas aceitas antes/depois (tolerância de relógio)
}

func NewTOTP(issuer string) *TOTP { return &TOTP{Issuer: issuer, Period: 30, Skew: 1} }

var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

// NewSecret gera 160 bits aleatórios em base32 (tamanho recomendado pela RFC 4226).
func (t *TOTP) NewSecret() (string, error) {
	b := make([]byte, 20)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return b32.EncodeToString(b), nil
}

// URI é o conteúdo do QR code lido pelo app autenticador.
func (t *TOTP) URI(secret, account string) string {
	label := url.PathEscape(t.Issuer + ":" + account)
	q := url.Values{"secret": {secret}, "issuer": {t.Issuer}, "algorithm": {"SHA1"}, "digits": {"6"},
		"period": {fmt.Sprint(t.Period)}}
	return "otpauth://totp/" + label + "?" + q.Encode()
}

// Code calcula o código de uma janela (exposto para testes e para o seed de demonstração).
func (t *TOTP) Code(secret string, counter int64) (string, error) {
	key, err := b32.DecodeString(strings.ToUpper(strings.TrimSpace(secret)))
	if err != nil {
		return "", err
	}
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(counter)) //nolint:gosec // contador de tempo é positivo
	mac := hmac.New(sha1.New, key)
	mac.Write(msg[:])
	sum := mac.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	v := (binary.BigEndian.Uint32(sum[off:off+4]) & 0x7fffffff) % 1_000_000
	return fmt.Sprintf("%06d", v), nil
}

func (t *TOTP) Counter(now time.Time) int64 { return now.Unix() / t.Period }

// Verify aceita o código da janela atual (± Skew) desde que a janela seja posterior
// à última usada — o mesmo código não serve duas vezes (proteção contra replay).
func (t *TOTP) Verify(secret, code string, now time.Time, lastCounter int64) (int64, bool) {
	code = strings.ReplaceAll(strings.TrimSpace(code), " ", "")
	if len(code) != 6 {
		return 0, false
	}
	cur := t.Counter(now)
	for c := cur - t.Skew; c <= cur+t.Skew; c++ {
		if c <= lastCounter {
			continue
		}
		want, err := t.Code(secret, c)
		if err == nil && subtle.ConstantTimeCompare([]byte(want), []byte(code)) == 1 {
			return c, true
		}
	}
	return 0, false
}

// Cipher cifra segredos guardados no banco (AES-256-GCM, nonce aleatório).
// Um vazamento do banco sozinho não revela os segredos TOTP.
type Cipher struct{ aead cipher.AEAD }

func NewCipher(key string) (*Cipher, error) {
	if len(key) < 32 {
		return nil, errors.New("chave de cifragem deve ter ao menos 32 caracteres")
	}
	sum := sha256.Sum256([]byte("workevent:data-key:" + key))
	block, err := aes.NewCipher(sum[:])
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Cipher{aead: aead}, nil
}

func (c *Cipher) Seal(plain string) (string, error) {
	nonce := make([]byte, c.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	return base64.RawStdEncoding.EncodeToString(c.aead.Seal(nonce, nonce, []byte(plain), nil)), nil
}

func (c *Cipher) Open(sealed string) (string, error) {
	raw, err := base64.RawStdEncoding.DecodeString(sealed)
	n := c.aead.NonceSize()
	if err != nil || len(raw) < n {
		return "", errors.New("segredo cifrado inválido")
	}
	plain, err := c.aead.Open(nil, raw[:n], raw[n:], nil)
	if err != nil {
		return "", errors.New("segredo cifrado inválido")
	}
	return string(plain), nil
}

// NewRecoveryCode gera um código de recuperação legível (ex.: 7KQ2-M9XD).
func NewRecoveryCode() (string, error) {
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789" // 32 símbolos, sem 0/O e 1/I
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	out := make([]byte, 0, 9)
	for i, v := range b {
		if i == 4 {
			out = append(out, '-')
		}
		out = append(out, alphabet[int(v)%len(alphabet)]) // 256 é múltiplo de 32: sem viés
	}
	return string(out), nil
}

// Métodos para satisfazer a porta TOTP da aplicação.
func (t *TOTP) NewRecoveryCode() (string, error)         { return NewRecoveryCode() }
func (t *TOTP) NormalizeRecoveryCode(code string) string { return NormalizeRecoveryCode(code) }

// NormalizeRecoveryCode aceita o código com ou sem hífen e em minúsculas.
func NormalizeRecoveryCode(code string) string {
	c := strings.ToUpper(strings.NewReplacer("-", "", " ", "").Replace(code))
	if len(c) != 8 {
		return c
	}
	return c[:4] + "-" + c[4:]
}
