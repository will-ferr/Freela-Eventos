package ratelimit

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func newLimiter(t *testing.T, limit int64) (*Redis, *miniredis.Miniredis) {
	t.Helper()
	mr := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	return NewRedis(client, "teste", limit, time.Minute, slog.New(slog.DiscardHandler)), mr
}

func TestRedis_LimitsPerKeyAcrossInstances(t *testing.T) {
	a, mr := newLimiter(t, 3)
	// Segunda "réplica" apontando para o mesmo Redis.
	b := NewRedis(redis.NewClient(&redis.Options{Addr: mr.Addr()}), "teste", 3, time.Minute, slog.New(slog.DiscardHandler))
	start := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC) // início exato da janela
	a.now = func() time.Time { return start }
	b.now = a.now
	ctx := context.Background()

	if !a.Take(ctx, "1.1.1.1") || !b.Take(ctx, "1.1.1.1") || !a.Take(ctx, "1.1.1.1") {
		t.Fatal("as 3 primeiras deveriam passar")
	}
	if b.Take(ctx, "1.1.1.1") {
		t.Error("a 4ª requisição (em outra réplica) deveria ser bloqueada")
	}
	if !a.Take(ctx, "2.2.2.2") {
		t.Error("outro IP tem o próprio limite")
	}
}

func TestRedis_SlidingWindowRecovers(t *testing.T) {
	l, _ := newLimiter(t, 2)
	start := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	l.now = func() time.Time { return start }
	ctx := context.Background()
	l.Take(ctx, "ip")
	l.Take(ctx, "ip")
	if l.Take(ctx, "ip") {
		t.Fatal("limite atingido")
	}
	l.now = func() time.Time { return start.Add(2 * time.Minute) }
	if !l.Take(ctx, "ip") {
		t.Error("depois da janela, volta a liberar")
	}
}

func TestRedis_FailOpen(t *testing.T) {
	l, mr := newLimiter(t, 1)
	mr.Close()
	if !l.Take(context.Background(), "ip") {
		t.Error("com Redis fora do ar, a requisição deve passar")
	}
}
