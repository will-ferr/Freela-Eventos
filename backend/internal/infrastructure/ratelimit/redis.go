// Package ratelimit implementa o limite de requisições compartilhado entre réplicas.
package ratelimit

import (
	"context"
	"log/slog"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

// Redis aplica janela deslizante aproximada (duas janelas fixas ponderadas), com
// estado no Redis: todas as réplicas da API enxergam o mesmo contador por IP.
//
// Se o Redis cair, a requisição passa (fail-open) e o erro vai para o log: um
// limitador indisponível não pode derrubar a aplicação inteira.
type Redis struct {
	client *redis.Client
	prefix string
	limit  int64
	window time.Duration
	log    *slog.Logger
	now    func() time.Time
}

func NewRedis(client *redis.Client, name string, limit int64, window time.Duration, log *slog.Logger) *Redis {
	return &Redis{client: client, prefix: "rl:" + name + ":", limit: limit, window: window, log: log, now: time.Now}
}

// script: incrementa a janela atual e devolve (atual, anterior) atomicamente.
var script = redis.NewScript(`
local cur = redis.call('INCR', KEYS[1])
if cur == 1 then redis.call('PEXPIRE', KEYS[1], ARGV[1]) end
local prev = tonumber(redis.call('GET', KEYS[2]) or '0')
return {cur, prev}
`)

func (r *Redis) Take(ctx context.Context, key string) bool {
	now := r.now()
	w := r.window.Milliseconds()
	slot := now.UnixMilli() / w
	curKey := r.prefix + key + ":" + strconv.FormatInt(slot, 10)
	prevKey := r.prefix + key + ":" + strconv.FormatInt(slot-1, 10)

	ctx, cancel := context.WithTimeout(ctx, 200*time.Millisecond)
	defer cancel()
	res, err := script.Run(ctx, r.client, []string{curKey, prevKey}, 2*w).Int64Slice()
	if err != nil || len(res) != 2 {
		r.log.WarnContext(ctx, "rate limit indisponível (Redis); liberando requisição", slog.Any("error", err))
		return true
	}
	// Peso da janela anterior = fração dela que ainda cai dentro da janela deslizante.
	elapsed := float64(now.UnixMilli()%w) / float64(w)
	estimate := float64(res[1])*(1-elapsed) + float64(res[0])
	return estimate <= float64(r.limit)
}
