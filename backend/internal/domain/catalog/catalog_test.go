package catalog

import (
	"testing"
	"time"
)

func TestValidateAvailability(t *testing.T) {
	ok := []Availability{{Weekday: 5, StartTime: "18:00", EndTime: "02:00"}, {Weekday: 6, StartTime: "10:00", EndTime: "22:00"}}
	if err := ValidateAvailability(ok); err != nil {
		t.Fatalf("janelas válidas rejeitadas: %v", err)
	}
	for name, items := range map[string][]Availability{
		"dia inválido":  {{Weekday: 7, StartTime: "10:00", EndTime: "12:00"}},
		"hora inválida": {{Weekday: 1, StartTime: "25:00", EndTime: "12:00"}},
		"início = fim":  {{Weekday: 1, StartTime: "10:00", EndTime: "10:00"}},
		"repetida":      {{Weekday: 1, StartTime: "10:00", EndTime: "12:00"}, {Weekday: 1, StartTime: "10:00", EndTime: "12:00"}},
	} {
		if ValidateAvailability(items) == nil {
			t.Errorf("%s: deveria ser rejeitada", name)
		}
	}
}

func TestCovers(t *testing.T) {
	sp, _ := time.LoadLocation("America/Sao_Paulo")
	items := []Availability{{Weekday: 5, StartTime: "18:00", EndTime: "04:00"}} // sexta à noite
	friday22 := time.Date(2026, 12, 4, 22, 0, 0, 0, sp)

	if !Covers(items, friday22, friday22.Add(5*time.Hour), sp) {
		t.Error("sexta 22h–03h está dentro da janela noturna")
	}
	if Covers(items, friday22, friday22.Add(7*time.Hour), sp) {
		t.Error("até as 05h passa do fim da janela")
	}
	if Covers(items, friday22.Add(24*time.Hour), friday22.Add(26*time.Hour), sp) {
		t.Error("sábado não tem janela")
	}
	saturday1am := time.Date(2026, 12, 5, 1, 0, 0, 0, sp)
	if !Covers(items, saturday1am, saturday1am.Add(3*time.Hour), sp) {
		t.Error("sábado 01h–04h está na janela noturna de sexta")
	}
	if Covers(items, saturday1am, saturday1am.Add(4*time.Hour), sp) {
		t.Error("sábado 01h–05h passa do fim da janela de sexta")
	}
}

func TestValidateEstablishment(t *testing.T) {
	zip := "30140071"
	e := &Establishment{Name: "Bar do Zé", Kind: "bar", Street: "Rua A", City: "Belo Horizonte", State: "mg", ZipCode: &zip}
	if err := ValidateEstablishment(e); err != nil {
		t.Fatalf("válido rejeitado: %v", err)
	}
	if e.State != "MG" {
		t.Error("UF deveria ser normalizada para maiúsculas")
	}
	for _, uf := range []string{"XX", "CA", "M"} {
		bad := *e
		bad.State = uf
		if ValidateEstablishment(&bad) == nil {
			t.Errorf("UF %q deveria ser rejeitada", uf)
		}
	}
	lat := 1.0
	bad := *e
	bad.Latitude = &lat
	if ValidateEstablishment(&bad) == nil {
		t.Error("latitude sem longitude deveria ser rejeitada")
	}
}

func TestSlugify(t *testing.T) {
	if got := Slugify("Garçom / Garçonete"); got != "garcom-garconete" {
		t.Errorf("slug = %q", got)
	}
}
