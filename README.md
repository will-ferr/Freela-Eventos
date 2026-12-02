# WorkEvent

Plataforma de gestão e contratação de freelancers para bares, restaurantes, casas noturnas,
festivais e eventos: publicação de vagas, candidaturas, escalas, controle de presença,
pagamentos e avaliações.

[![CI](https://github.com/will-ferr/Freela-Eventos/actions/workflows/ci.yml/badge.svg)](https://github.com/will-ferr/Freela-Eventos/actions/workflows/ci.yml)

| Camada | Tecnologias |
|---|---|
| Backend | Go · Gin · Clean Architecture · GORM · PostgreSQL · golang-migrate · Swagger |
| Frontend | Vue 3 · TypeScript · Vite · Tailwind CSS · Pinia · Vue Router · Axios |
| Infra | Docker · Docker Compose · Nginx · Caddy (HTTPS) · Mailpit · Redis (opcional) · GitHub Actions |
| Observabilidade | slog (JSON) · Prometheus · Grafana · OpenTelemetry · Jaeger |
| Testes | `go test` · testes de integração com PostgreSQL · Vitest · Vue Test Utils · Playwright (E2E) |

## Funcionalidades

| Perfil | O que faz |
|---|---|
| **Freelancer** | perfil profissional (funções, experiência, disponibilidade semanal), busca de vagas com filtros (cidade, função, valor, data, "cabe na minha agenda"), candidaturas, agenda com check-in/check-out (geolocalização opcional), desistência com 12h de antecedência, extrato de ganhos, avaliações |
| **Contratante** | estabelecimentos, eventos e vagas, análise de candidatos (nota, histórico), aprovação com controle de vagas e de conflito de horário, escala do evento, confirmação de presença, registro e baixa de pagamentos, relatórios por evento/mês/profissional, avaliações |
| **Admin** | usuários (suspensão encerra as sessões), categorias de função, painel da plataforma com crescimento mensal, status do sistema |
| **Todos** | painel por perfil, notificações **em tempo real** (candidatura, aprovação, escala, cancelamento, pagamento, avaliação), confirmação de e-mail, recuperação de senha, **verificação em duas etapas** (app autenticador + códigos de recuperação), foto de perfil |

Regras que o banco garante mesmo sob concorrência (ver [ADR-0005](docs/adr/0005-integridade-e-concorrencia.md)):
um freelancer nunca é escalado em dois turnos sobrepostos, uma vaga nunca passa do número
de posições, uma candidatura por vaga, uma avaliação por trabalho e por lado, auditoria
imutável.

## Arquitetura

```
 Navegador ──HTTPS──► frontend (Nginx) ──/api/*──► backend (Go/Gin) ──► PostgreSQL
                         │  SPA estática               │  ▲
                         │  X-Request-ID               │  └── migrate (one-shot, antes da API)
                                                       ├── /metrics ◄── Prometheus ◄── Grafana
                                                       └── OTLP ──────► Jaeger
```

- Frontend e API na **mesma origem**: o Nginx faz proxy de `/api`, sem CORS em produção.
- O backend segue **Clean Architecture** (`domain → application → infrastructure / interfaces`).
- Decisões registradas em [`docs/adr`](docs/adr):
  [arquitetura](docs/adr/0001-clean-architecture.md) ·
  [migrations](docs/adr/0002-migrations-sql.md) ·
  [tokens](docs/adr/0003-estrategia-de-tokens.md) ·
  [observabilidade](docs/adr/0004-observabilidade.md) ·
  [integridade e concorrência](docs/adr/0005-integridade-e-concorrencia.md) ·
  [segurança da conta e tempo real](docs/adr/0006-seguranca-da-conta-e-tempo-real.md)
- Revisão de segurança: [`docs/seguranca.md`](docs/seguranca.md).

## Como executar

Pré-requisito: Docker Desktop (ou Docker Engine + Compose v2).

```bash
cp .env.example .env          # ajuste POSTGRES_PASSWORD e JWT_SECRET (openssl rand -base64 48)
docker compose up -d --build
```

Para ter um administrador, preencha `BOOTSTRAP_ADMIN_EMAIL` e `BOOTSTRAP_ADMIN_PASSWORD` no
`.env` antes de subir: a API cria a conta se ela ainda não existir. Contratantes e freelancers
se cadastram pela tela **Criar conta**.

**Dados de demonstração** (contratante, 4 freelancers, evento concluído com presença,
pagamentos e avaliações, próximos eventos com vagas e candidaturas):

```bash
docker compose run --rm --entrypoint /app/seed backend   # ou: make seed
```

Rodar de novo é seguro: se os eventos de demonstração já passaram, o seed cria uma nova
leva de eventos futuros (com vagas e candidaturas) — a demo nunca fica "vazia".

Todas as contas usam a senha `Demo12345`: `contratante@demo.workevent.local`,
`ana.bartender@demo.workevent.local`, `bruno.garcom@…`, `carla.seguranca@…`, `diego.barback@…`.

**E-mails** (confirmação de conta, redefinição de senha) não saem para a internet em
desenvolvimento: abra a caixa de teste do **Mailpit** em http://localhost:8025.

| Serviço | URL |
|---|---|
| Aplicação | http://localhost:8000 |
| API (direto) | http://localhost:8080/api/v1/health/ready |
| Swagger | http://localhost:8000/api/v1/docs/index.html |
| Mailpit (e-mails de teste) | http://localhost:8025 |

**Produção** (HTTPS automático com Caddy, backups diários, 2FA obrigatório para admin):
veja [`docs/deploy.md`](docs/deploy.md).

> **Porta ocupada?** Se outro PostgreSQL já usa a 5432 (ou qualquer porta acima), troque
> `POSTGRES_PORT`, `BACKEND_PORT` ou `FRONTEND_PORT` no `.env`.

### Modo desenvolvimento (hot reload)

```bash
docker compose -f docker-compose.yml -f docker-compose.dev.yml up --build
```

Frontend em http://localhost:5173 (Vite + HMR); backend recompila a cada alteração (air).

### Com observabilidade

```bash
OTEL_TRACING_ENABLED=true docker compose --profile observability up -d --build
```

| Ferramenta | URL | |
|---|---|---|
| Grafana | http://localhost:3000 | dashboard **WorkEvent — API** já provisionado |
| Prometheus | http://localhost:9090 | métricas e [alertas](observability/prometheus/alerts.yml) |
| Jaeger | http://localhost:16686 | traces por requisição e por query SQL |

> No PowerShell, defina a variável antes: `$env:OTEL_TRACING_ENABLED="true"; docker compose --profile observability up -d --build`

**Investigando um erro:** a tela de erro mostra um *código de suporte* (o `X-Request-ID`).
Ele aparece no access log do Nginx, em todos os logs da API (`request_id`) e leva ao
`trace_id` correspondente no Jaeger.

## Testes

```bash
# Backend — unitários
cd backend && go test -cover ./...

# Backend — integração (PostgreSQL real; banco workevent_test criado no modo dev)
TEST_DATABASE_URL="postgres://workevent:SENHA@localhost:5432/workevent_test?sslmode=disable" \
  go test -tags=integration -count=1 -p 1 ./...

# Frontend
cd frontend && npm test            # ou npm run test:coverage

# E2E (Playwright) — com a stack no ar (docker compose up)
cd frontend && npx playwright install chromium && npm run test:e2e
```

> Os E2E criam várias contas em sequência a partir do mesmo IP; suba a stack com
> `AUTH_RATE_LIMIT_PER_MINUTE=1000 RATE_LIMIT_RPS=200 RATE_LIMIT_BURST=400` (como no CI).

O CI ([`.github/workflows/ci.yml`](.github/workflows/ci.yml)) executa em todo push/PR:
gofmt, Swagger atualizado, `go vet`, golangci-lint, testes com race detector, testes de
integração contra PostgreSQL, ESLint, type-check, Vitest com cobertura, build, build das
imagens Docker, validação dos compose de dev e produção e **E2E com Playwright** contra a
stack completa (inclusive o seed de demonstração).

O que já é coberto:

- **Backend:** validação de configuração; mapeamento de erros de domínio para HTTP (sem vazar
  detalhes internos); request id (inclusive contra log injection); recovery de panic; métricas
  por rota; rate limit por IP; headers de segurança e CORS; readiness com timeout;
  reversibilidade das migrations; constraints do banco; spans SQL sem valores de parâmetros.
- **Regras de negócio (unitários):** conflito de horário, prazos, transições de status, cálculo
  de valor estimado (hora/diária/fechado), atraso e janela de check-in, cobertura de
  disponibilidade (inclusive janelas que atravessam a meia-noite), validações.
- **Fluxos completos (integração, API real + PostgreSQL):** rotação de refresh e detecção de
  reuso; RBAC; isolamento entre contratantes; privacidade do contato do freelancer;
  candidatura duplicada; vaga lotada; conflito de agenda; **5 aprovações simultâneas para 1
  vaga (exatamente 1 vence)**; presença → conclusão → pagamento → avaliações; cancelamento
  de evento em cascata; desistência reabrindo a vaga; suspensão pelo admin; dashboards;
  confirmação de e-mail bloqueando publicar/candidatar; redefinição de senha (uso único,
  expiração, sessões encerradas); 2FA (anti-replay, códigos de recuperação, admin
  bloqueado sem 2FA); upload de foto (re-codificação, path traversal); **notificação
  chegando pelo stream SSE**.
- **Acessibilidade (axe-core, WCAG 2.1 AA):** login, cadastro, painéis, busca, detalhe da
  vaga, agenda, perfil, conta, eventos, candidatos, financeiro e diálogos — nos temas claro
  e escuro. Qualquer violação séria quebra o CI.
- **Performance:** orçamento de bundle no CI (JS inicial ≤ 110 KB gzip; hoje ~83 KB).
  Lighthouse na tela de login: 98/100/100/100 (celular) e 100/100/100/100 (desktop).
- **E2E (Playwright, navegador real):** contratação completa com dois navegadores e aviso em
  tempo real; recuperação de senha pelo e-mail (Mailpit); ativação de 2FA e login com
  código de recuperação; navegação no celular sem rolagem horizontal.
- **Frontend:** fila de refresh do token (várias requisições expiradas → um único refresh;
  erro passageiro não derruba a sessão), login em duas etapas, stream de notificações
  (reconexão com ticket novo), guarda de rotas por perfil, normalização de erros da API; `useAsync`; toasts; tema;
  formatação; layout responsivo; captura global de erros.

## Estrutura

```
backend/
  cmd/api, cmd/migrate, cmd/seed  pontos de entrada
  config/                     configuração via ambiente (validada no boot)
  internal/domain/            entidades e regras de negócio (sem frameworks)
  internal/application/       casos de uso
  internal/infrastructure/    postgres, segurança (bcrypt/JWT/TOTP), e-mail, fotos, tempo real, rate limit, telemetria
  internal/bootstrap/         composição das dependências + testes de fluxo da API
  internal/interfaces/http/   handlers, middlewares, rotas
  migrations/                 SQL versionado (embutido no binário)
  docs/                       Swagger gerado
frontend/src/
  components/ composables/ layouts/ pages/ router/ services/ stores/ types/ utils/
observability/                Prometheus, alertas e Grafana provisionados
frontend/e2e/                 testes E2E (Playwright)
deploy/                       Caddyfile (HTTPS) e script de backup
docs/                         ADRs, revisão de segurança, guia de deploy
```

## Roadmap

- [x] **Etapa 1 — Fundação:** estrutura, Docker, PostgreSQL, migrations, integração front/back,
  testes e observabilidade
- [x] **Etapa 2 — Autenticação:** JWT + refresh rotativo em cookie httpOnly, RBAC, perfis
- [x] **Etapa 3 — Cadastros:** freelancers, contratantes, estabelecimentos, categorias e disponibilidade
- [x] **Etapa 4 — Oportunidades:** busca com filtros e candidaturas
- [x] **Etapa 5 — Operação:** eventos, agenda (mês/semana/dia), escalas e presença
- [x] **Etapa 6 — Financeiro e avaliações**
- [x] **Etapa 7 — Dashboards e notificações**
- [x] **Etapa 8 — Finalização:** testes de fluxo, Swagger, revisão de segurança, Docker
- [x] **Etapa 9 — Pronto para produção:** confirmação de e-mail e recuperação de senha
  (SMTP + Mailpit), verificação em duas etapas, notificações em tempo real (SSE), upload
  de foto, rate limit com Redis, seed de demonstração, deploy com HTTPS e backups, E2E
