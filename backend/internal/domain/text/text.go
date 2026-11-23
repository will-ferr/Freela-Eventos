// Package text tem utilitários de texto usados por várias regras de domínio.
package text

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Slug converte "Garçom / Garçonete" em "garcom-garconete".
func Slug(s string) string {
	var b strings.Builder
	dash := false
	for _, r := range norm.NFD.String(strings.ToLower(s)) {
		switch {
		case unicode.Is(unicode.Mn, r):
			continue // remove acentos
		case r >= 'a' && r <= 'z' || r >= '0' && r <= '9':
			b.WriteRune(r)
			dash = false
		default:
			if !dash && b.Len() > 0 {
				b.WriteByte('-')
				dash = true
			}
		}
	}
	return strings.TrimSuffix(b.String(), "-")
}

// Ptr devolve nil para strings vazias (após trim), útil para colunas opcionais.
func Ptr(s string) *string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	return &s
}

func Val(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}
