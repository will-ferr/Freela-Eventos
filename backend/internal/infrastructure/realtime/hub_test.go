package realtime

import (
	"testing"

	"github.com/google/uuid"
)

func TestHub_DeliversOnlyToTheUser(t *testing.T) {
	h := NewHub()
	ana, bia := uuid.New(), uuid.New()
	chA, cancelA, _ := h.Subscribe(ana)
	chB, cancelB, _ := h.Subscribe(bia)
	defer cancelA()
	defer cancelB()

	h.Publish(ana, Event{Name: "notification", Data: "oi"})
	if e := <-chA; e.Data != "oi" {
		t.Errorf("evento = %v", e)
	}
	select {
	case e := <-chB:
		t.Errorf("outro usuário recebeu %v", e)
	default:
	}
}

func TestHub_LimitsSlowClientsAndConnections(t *testing.T) {
	h := NewHub()
	h.MaxPerUser = 2
	u := uuid.New()
	_, c1, ok1 := h.Subscribe(u)
	_, c2, ok2 := h.Subscribe(u)
	_, _, ok3 := h.Subscribe(u)
	if !ok1 || !ok2 || ok3 {
		t.Fatalf("limite de conexões: %v %v %v", ok1, ok2, ok3)
	}
	for range 100 { // buffer cheio não pode travar quem publica
		h.Publish(u, Event{Name: "x"})
	}
	c1()
	c1() // cancelar duas vezes é seguro
	c2()
	if h.Connections() != 0 {
		t.Error("assinaturas deveriam ter sido removidas")
	}
}

func TestHub_CloseEndsStreams(t *testing.T) {
	h := NewHub()
	ch, cancel, _ := h.Subscribe(uuid.New())
	h.Close()
	if _, open := <-ch; open {
		t.Error("canal deveria fechar no shutdown")
	}
	cancel() // após Close, não pode dar panic
	if _, _, ok := h.Subscribe(uuid.New()); ok {
		t.Error("hub fechado não aceita novas conexões")
	}
}
