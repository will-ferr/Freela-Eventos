# ADR-0005 — Regras críticas garantidas pelo banco, não só pelo código

**Status:** aceito · **Data:** 2026-11-23

## Contexto
Os erros mais caros do domínio acontecem sob concorrência: dois contratantes (ou duas abas)
aprovando candidatos ao mesmo tempo, um freelancer aprovado em dois eventos no mesmo
horário, um pagamento marcado como pago sem data. Checar só na aplicação
("SELECT … e depois INSERT") deixa uma janela em que duas requisições passam juntas.

## Decisão
Cada regra crítica tem uma **verificação na aplicação** (para devolver uma mensagem clara)
e uma **garantia no banco** (para ser impossível violá-la):

| Regra | Aplicação | Banco |
|---|---|---|
| Freelancer não trabalha em dois turnos sobrepostos | `staffing.Overlaps` antes de aprovar | `EXCLUDE USING gist (freelancer_id WITH =, tstzrange(starts_at, ends_at) WITH &&)` em `event_workers` (escalas confirmadas ou concluídas) |
| Vaga não passa do número de posições | aprovação faz `SELECT … FOR UPDATE` na vaga e reconta | `CHECK (slots BETWEEN 1 AND 500)` + contagem dentro da transação travada |
| Uma candidatura por vaga | `CanApply` | `UNIQUE (opportunity_id, freelancer_id)` |
| Uma avaliação por trabalho e por lado | `CreateReview` | `UNIQUE (event_worker_id, reviewer_id)`, `CHECK rating 1–5` |
| Pagamento pago tem data | `MarkPaid` | `CHECK ((status = 'paid') = (paid_at IS NOT NULL))` |
| Evento cancelado tem motivo | `CancelEvent` exige motivo | `CHECK` em `events` |
| Auditoria imutável | só `INSERT` | trigger `prevent_audit_change` bloqueia `UPDATE`/`DELETE` |

Violações do banco são traduzidas em `infrastructure/persistence/postgres.translate`
(`23505`, `23P01`, `23514`, `23503`) para erros de domínio — o cliente recebe
`SCHEDULE_CONFLICT`, `NO_SLOTS` etc., nunca um 500.

Efeitos colaterais (notificações) são acumulados em um *outbox* em memória e enviados só
**depois do commit**: uma transação desfeita não gera aviso falso.

## Consequências
- O teste de integração `TestFlow_ConcurrentApprovalsRespectSlots` dispara 5 aprovações
  simultâneas para 1 vaga e verifica que exatamente 1 vence.
- Requer a extensão `btree_gist` (incluída na imagem oficial do PostgreSQL).
- Mudanças nessas regras exigem migration, não só código — intencional.
