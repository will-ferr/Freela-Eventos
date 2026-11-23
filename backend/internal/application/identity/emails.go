package identity

import (
	"bytes"
	"html/template"
	"strings"
)

// Modelos dos e-mails transacionais. html/template escapa nome e link.
var emailLayout = template.Must(template.New("email").Parse(`<!doctype html>
<html lang="pt-BR"><body style="margin:0;background:#f4f4f5;font-family:Arial,Helvetica,sans-serif;color:#18181b">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="padding:24px 12px"><tr><td align="center">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="max-width:520px;background:#ffffff;border-radius:12px;padding:28px">
<tr><td style="font-size:20px;font-weight:bold;padding-bottom:16px">Work<span style="color:#d97706">Event</span></td></tr>
<tr><td style="font-size:15px;line-height:1.6">
<p>Olá, {{.Name}}!</p>
<p>{{.Intro}}</p>
<p style="padding:12px 0"><a href="{{.Link}}" style="background:#f59e0b;color:#18181b;text-decoration:none;font-weight:bold;padding:12px 20px;border-radius:8px;display:inline-block">{{.Action}}</a></p>
<p style="font-size:13px;color:#52525b">{{.Note}}</p>
<p style="font-size:12px;color:#71717a;word-break:break-all">Se o botão não funcionar, copie este endereço no navegador:<br>{{.Link}}</p>
</td></tr></table></td></tr></table></body></html>`))

type emailData struct{ Name, Intro, Action, Link, Note string }

func render(to, subject string, d emailData) Email {
	var html bytes.Buffer
	_ = emailLayout.Execute(&html, d)
	text := strings.Join([]string{"Olá, " + d.Name + "!", "", d.Intro, "", d.Action + ": " + d.Link, "", d.Note}, "\n")
	return Email{To: to, Subject: subject, Text: text, HTML: html.String()}
}

func firstName(name string) string {
	if f := strings.Fields(name); len(f) > 0 {
		return f[0]
	}
	return name
}

func verificationEmail(name, to, link string) Email {
	return render(to, "Confirme seu e-mail no WorkEvent", emailData{
		Name:   firstName(name),
		Intro:  "Falta só um passo: confirme seu e-mail para publicar vagas ou se candidatar a trabalhos.",
		Action: "Confirmar e-mail",
		Link:   link,
		Note:   "O link vale por 24 horas. Se você não criou uma conta, ignore esta mensagem.",
	})
}

func resetEmail(name, to, link string) Email {
	return render(to, "Redefinição de senha do WorkEvent", emailData{
		Name:   firstName(name),
		Intro:  "Recebemos um pedido para redefinir sua senha.",
		Action: "Criar nova senha",
		Link:   link,
		Note:   "O link vale por 1 hora e só pode ser usado uma vez. Se não foi você, ignore este e-mail: sua senha continua a mesma.",
	})
}
