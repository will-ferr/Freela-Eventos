// Package mail envia e-mails transacionais (verificação de conta, redefinição de senha).
package mail

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"strings"
	"time"
)

// Message é um e-mail com versão em texto e em HTML.
type Message struct {
	To      string
	Subject string
	Text    string
	HTML    string
}

type Config struct {
	Host     string
	Port     int
	Username string
	Password string
	From     string // "WorkEvent <nao-responda@exemplo.com>"
	TLS      string // none | starttls | tls
}

// SMTP envia pelo servidor configurado. Sem dependências externas: net/smtp basta
// para Mailpit (dev), SES, Postmark, Resend ou qualquer provedor SMTP.
type SMTP struct {
	cfg     Config
	timeout time.Duration
}

func NewSMTP(cfg Config) (*SMTP, error) {
	if _, err := mail.ParseAddress(cfg.From); err != nil {
		return nil, fmt.Errorf("SMTP_FROM inválido: %w", err)
	}
	switch cfg.TLS {
	case "none", "starttls", "tls":
	default:
		return nil, fmt.Errorf("SMTP_TLS deve ser none, starttls ou tls (recebido %q)", cfg.TLS)
	}
	return &SMTP{cfg: cfg, timeout: 15 * time.Second}, nil
}

func (s *SMTP) Send(ctx context.Context, m Message) error {
	if strings.ContainsAny(m.To+m.Subject, "\r\n") {
		return errors.New("cabeçalho com quebra de linha") // impede header injection
	}
	from, _ := mail.ParseAddress(s.cfg.From)
	to, err := mail.ParseAddress(m.To)
	if err != nil {
		return err
	}
	body, err := build(from, to, m)
	if err != nil {
		return err
	}

	addr := net.JoinHostPort(s.cfg.Host, fmt.Sprint(s.cfg.Port))
	d := &net.Dialer{Timeout: s.timeout}
	var conn net.Conn
	if s.cfg.TLS == "tls" {
		td := &tls.Dialer{NetDialer: d, Config: &tls.Config{ServerName: s.cfg.Host, MinVersion: tls.VersionTLS12}}
		conn, err = td.DialContext(ctx, "tcp", addr)
	} else {
		conn, err = d.DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return fmt.Errorf("conectando ao SMTP: %w", err)
	}
	deadline := time.Now().Add(s.timeout)
	if dl, ok := ctx.Deadline(); ok && dl.Before(deadline) {
		deadline = dl
	}
	_ = conn.SetDeadline(deadline)

	c, err := smtp.NewClient(conn, s.cfg.Host)
	if err != nil {
		_ = conn.Close()
		return err
	}
	defer c.Close()
	if s.cfg.TLS == "starttls" {
		if err := c.StartTLS(&tls.Config{ServerName: s.cfg.Host, MinVersion: tls.VersionTLS12}); err != nil {
			return fmt.Errorf("STARTTLS: %w", err)
		}
	}
	if s.cfg.Username != "" {
		// PlainAuth recusa enviar a senha sem TLS (exceto para localhost).
		if err := c.Auth(smtp.PlainAuth("", s.cfg.Username, s.cfg.Password, s.cfg.Host)); err != nil {
			return fmt.Errorf("autenticação SMTP: %w", err)
		}
	}
	if err := c.Mail(from.Address); err != nil {
		return err
	}
	if err := c.Rcpt(to.Address); err != nil {
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(body); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return c.Quit()
}

// build monta a mensagem MIME multipart/alternative (texto + HTML, quoted-printable).
func build(from, to *mail.Address, m Message) ([]byte, error) {
	var b strings.Builder
	boundary := randomHex(12)
	host := from.Address[strings.LastIndex(from.Address, "@")+1:]
	headers := []string{
		"From: " + from.String(),
		"To: " + to.String(),
		"Subject: " + mime.QEncoding.Encode("utf-8", m.Subject),
		"Date: " + time.Now().Format(time.RFC1123Z),
		"Message-ID: <" + randomHex(16) + "@" + host + ">",
		"MIME-Version: 1.0",
		`Content-Type: multipart/alternative; boundary="` + boundary + `"`,
		"Auto-Submitted: auto-generated",
	}
	b.WriteString(strings.Join(headers, "\r\n") + "\r\n\r\n")
	for _, part := range []struct{ ctype, content string }{{"text/plain", m.Text}, {"text/html", m.HTML}} {
		b.WriteString("--" + boundary + "\r\n")
		b.WriteString("Content-Type: " + part.ctype + "; charset=utf-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n")
		qp := quotedprintable.NewWriter(&b)
		if _, err := qp.Write([]byte(part.content)); err != nil {
			return nil, err
		}
		if err := qp.Close(); err != nil {
			return nil, err
		}
		b.WriteString("\r\n")
	}
	b.WriteString("--" + boundary + "--\r\n")
	return []byte(b.String()), nil
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// Log não envia nada: registra que o e-mail seria enviado (sem o conteúdo, que tem
// links com tokens). Usado quando SMTP_HOST não está configurado.
type Log struct{ L *slog.Logger }

func (l Log) Send(ctx context.Context, m Message) error {
	l.L.WarnContext(ctx, "SMTP não configurado: e-mail não enviado", slog.String("subject", m.Subject))
	return nil
}
