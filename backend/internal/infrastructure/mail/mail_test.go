package mail

import (
	"bufio"
	"context"
	"io"
	"mime"
	"net"
	"net/mail"
	"strings"
	"testing"
)

func TestBuild_MultipartWithEncodedSubject(t *testing.T) {
	from, _ := mail.ParseAddress("WorkEvent <nao-responda@workevent.dev>")
	to, _ := mail.ParseAddress("ana@exemplo.com")
	raw, err := build(from, to, Message{Subject: "Confirme seu e-mail ✓", Text: "Olá, Ana", HTML: "<p>Olá, Ana</p>"})
	if err != nil {
		t.Fatal(err)
	}
	msg, err := mail.ReadMessage(strings.NewReader(string(raw)))
	if err != nil {
		t.Fatalf("mensagem inválida: %v", err)
	}
	subj, _ := new(mime.WordDecoder).DecodeHeader(msg.Header.Get("Subject"))
	if subj != "Confirme seu e-mail ✓" {
		t.Errorf("assunto = %q", subj)
	}
	if !strings.HasPrefix(msg.Header.Get("Content-Type"), "multipart/alternative") {
		t.Error("deveria ter versão texto e HTML")
	}
	body, _ := io.ReadAll(msg.Body)
	if !strings.Contains(string(body), "text/plain") || !strings.Contains(string(body), "text/html") {
		t.Error("partes ausentes")
	}
}

func TestSend_RejectsHeaderInjection(t *testing.T) {
	s, _ := NewSMTP(Config{Host: "127.0.0.1", Port: 1, From: "a@b.co", TLS: "none"})
	if err := s.Send(context.Background(), Message{To: "x@y.co\r\nBcc: z@w.co", Subject: "oi"}); err == nil {
		t.Error("quebra de linha no destinatário deveria ser recusada")
	}
}

func TestNewSMTP_Validates(t *testing.T) {
	if _, err := NewSMTP(Config{From: "invalido", TLS: "none"}); err == nil {
		t.Error("remetente inválido")
	}
	if _, err := NewSMTP(Config{From: "a@b.co", TLS: "ssl3"}); err == nil {
		t.Error("modo TLS inválido")
	}
}

// Servidor SMTP mínimo para verificar o diálogo completo.
func TestSend_TalksSMTP(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	got := make(chan string, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		r := bufio.NewReader(conn)
		write := func(s string) { _, _ = conn.Write([]byte(s + "\r\n")) }
		write("220 teste")
		var data strings.Builder
		inData := false
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			if inData {
				if line == ".\r\n" {
					inData = false
					write("250 ok")
					got <- data.String()
					continue
				}
				data.WriteString(line)
				continue
			}
			switch cmd := strings.ToUpper(strings.TrimSpace(line)); {
			case strings.HasPrefix(cmd, "EHLO"), strings.HasPrefix(cmd, "HELO"):
				write("250 teste")
			case cmd == "DATA":
				inData = true
				write("354 envie")
			case cmd == "QUIT":
				write("221 tchau")
				return
			default:
				write("250 ok")
			}
		}
	}()
	port := ln.Addr().(*net.TCPAddr).Port
	s, _ := NewSMTP(Config{Host: "127.0.0.1", Port: port, From: "WorkEvent <nao-responda@workevent.dev>", TLS: "none"})
	if err := s.Send(context.Background(), Message{To: "ana@exemplo.com", Subject: "Oi", Text: "link", HTML: "<b>link</b>"}); err != nil {
		t.Fatal(err)
	}
	if body := <-got; !strings.Contains(body, "To: <ana@exemplo.com>") {
		t.Errorf("corpo recebido: %s", body)
	}
}
