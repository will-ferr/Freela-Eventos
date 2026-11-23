package staffing

import (
	"errors"
	"testing"
	"time"
)

var base = time.Date(2026, 12, 5, 22, 0, 0, 0, time.UTC) // sexta 22h

func at(h float64) time.Time { return base.Add(time.Duration(h * float64(time.Hour))) }

func TestOverlaps(t *testing.T) {
	cases := []struct {
		name           string
		aS, aE, bS, bE float64
		want           bool
	}{
		{"sobreposição parcial", 0, 4, 3, 6, true},
		{"um dentro do outro", 0, 8, 2, 3, true},
		{"encostados não conflitam", 0, 4, 4, 8, false},
		{"separados", 0, 2, 5, 6, false},
		{"turno que vira a noite", 0, 7, 6, 10, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Overlaps(at(c.aS), at(c.aE), at(c.bS), at(c.bE)); got != c.want {
				t.Errorf("Overlaps = %v, esperado %v", got, c.want)
			}
		})
	}
}

func TestCanApply(t *testing.T) {
	o := &Opportunity{Status: OppOpen, ApplicationDeadline: at(-2), StartsAt: at(0)}
	if err := CanApply(o, at(-3)); err != nil {
		t.Fatalf("vaga aberta dentro do prazo deveria aceitar: %v", err)
	}
	if err := CanApply(o, at(-2)); !errors.Is(err, ErrDeadlinePassed) {
		t.Errorf("no exato prazo deveria recusar, obteve %v", err)
	}
	o.Status = OppFilled
	if err := CanApply(o, at(-3)); !errors.Is(err, ErrNotOpen) {
		t.Errorf("vaga preenchida não aceita candidatura, obteve %v", err)
	}
}

func TestStatusAfterHeadcount(t *testing.T) {
	o := &Opportunity{Status: OppOpen, Slots: 2, ApplicationDeadline: at(-1)}
	if s := StatusAfterHeadcount(o, 2, at(-5)); s != OppFilled {
		t.Errorf("com todas as vagas ocupadas deveria ficar preenchida, obteve %s", s)
	}
	o.Status = OppFilled
	if s := StatusAfterHeadcount(o, 1, at(-5)); s != OppOpen {
		t.Errorf("vaga liberada antes do prazo reabre, obteve %s", s)
	}
	if s := StatusAfterHeadcount(o, 1, at(-0.5)); s != OppUnderReview {
		t.Errorf("vaga liberada após o prazo fica em análise, obteve %s", s)
	}
	o.Status = OppCancelled
	if s := StatusAfterHeadcount(o, 0, at(-5)); s != OppCancelled {
		t.Errorf("vaga cancelada não muda, obteve %s", s)
	}
}

func TestValidateOpportunity(t *testing.T) {
	ev := &Event{StartsAt: at(0), EndsAt: at(6)}
	valid := func() *Opportunity {
		return &Opportunity{Slots: 3, PayType: PayHourly, PayAmountCents: 2500, StartsAt: at(-1), EndsAt: at(6),
			ApplicationDeadline: at(-24)}
	}
	if err := ValidateOpportunity(valid(), ev); err != nil {
		t.Fatalf("vaga válida rejeitada: %v", err)
	}
	cases := map[string]func(o *Opportunity){
		"sem vagas":           func(o *Opportunity) { o.Slots = 0 },
		"tipo de pagamento":   func(o *Opportunity) { o.PayType = "semanal" },
		"fim antes do início": func(o *Opportunity) { o.EndsAt = o.StartsAt },
		"turno de 25h":        func(o *Opportunity) { o.EndsAt = o.StartsAt.Add(25 * time.Hour) },
		"prazo após início":   func(o *Opportunity) { o.ApplicationDeadline = o.StartsAt.Add(time.Minute) },
		"fora do evento":      func(o *Opportunity) { o.StartsAt, o.EndsAt = at(30), at(34) },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			o := valid()
			mutate(o)
			if ValidateOpportunity(o, ev) == nil {
				t.Error("deveria ser rejeitada")
			}
		})
	}
}

func TestEstimatedPay(t *testing.T) {
	// 5h10 por hora: arredonda para cima em blocos de 15 min (5h15).
	if got := EstimatedPayCents(PayHourly, 2000, at(0), at(0).Add(5*time.Hour+10*time.Minute)); got != 10500 {
		t.Errorf("por hora = %d, esperado 10500", got)
	}
	if got := EstimatedPayCents(PayDaily, 15000, at(0), at(30)); got != 30000 {
		t.Errorf("diária de 30h = %d, esperado 2 diárias", got)
	}
	if got := EstimatedPayCents(PayFixed, 9000, at(0), at(10)); got != 9000 {
		t.Errorf("valor fechado = %d", got)
	}
}

func TestLatenessAndCheckIn(t *testing.T) {
	if LateMinutes(at(0), at(0).Add(10*time.Minute)) != 0 {
		t.Error("até 10 min é tolerância")
	}
	if got := LateMinutes(at(0), at(0).Add(25*time.Minute)); got != 25 {
		t.Errorf("atraso = %d, esperado 25", got)
	}

	w := &Worker{Status: WorkerConfirmed, StartsAt: at(0), EndsAt: at(6)}
	if err := CheckInAllowed(w, at(-1.5)); !errors.Is(err, ErrCheckInWindow) {
		t.Error("check-in mais de 1h antes deve ser recusado")
	}
	if err := CheckInAllowed(w, at(-0.5)); err != nil {
		t.Errorf("check-in 30 min antes deve ser aceito: %v", err)
	}
	if err := CheckInAllowed(w, at(6)); !errors.Is(err, ErrCheckInWindow) {
		t.Error("check-in após o fim deve ser recusado")
	}
	w.Status = WorkerCancelled
	if err := CheckInAllowed(w, at(0)); !errors.Is(err, ErrInvalidStatus) {
		t.Error("escala cancelada não faz check-in")
	}
}

func TestFinalWorkerStatus(t *testing.T) {
	for status, want := range map[string]string{AttPresent: WorkerCompleted, AttLate: WorkerCompleted,
		AttAbsent: WorkerNoShow, AttPending: WorkerNoShow} {
		if got := FinalWorkerStatus(&Attendance{Status: status}); got != want {
			t.Errorf("%s → %s, esperado %s", status, got, want)
		}
	}
	if FinalWorkerStatus(nil) != WorkerNoShow {
		t.Error("sem registro de presença conta como ausência")
	}
}
