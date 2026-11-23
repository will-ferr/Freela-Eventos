# Deploy em produção

Guia para colocar o WorkEvent no ar em um servidor Linux (VPS) com HTTPS automático,
e-mail transacional e backups diários. Tempo estimado: 30 minutos.

## O que sobe

```
Internet ──443──► caddy (HTTPS, Let's Encrypt, HSTS) ──► frontend (Nginx: SPA + /api) ──► backend ──► postgres
                                                                                   backup ─┘ (pg_dump diário + fotos)
```

Só as portas 80 e 443 ficam abertas. Banco, API, Mailpit e ferramentas de observabilidade
não são publicados.

## Pré-requisitos

| Item | Observação |
|---|---|
| Servidor | Ubuntu 22.04+ com 2 GB de RAM (1 vCPU basta para começar) |
| Docker | Docker Engine + Compose v2 (`curl -fsSL https://get.docker.com \| sh`) |
| Domínio | Registro DNS **A** (e **AAAA**, se houver IPv6) apontando para o servidor |
| E-mail transacional | Qualquer provedor SMTP: Amazon SES, Postmark, Resend, Brevo, Mailgun… |
| Firewall | Liberar 22 (SSH), 80 e 443 |

## 1. Configurar

```bash
git clone https://github.com/will-ferr/Freela-Eventos.git workevent && cd workevent
cp .env.example .env
```

Edite o `.env` — os itens obrigatórios em produção:

```ini
POSTGRES_PASSWORD=<openssl rand -base64 32>
JWT_SECRET=<openssl rand -base64 48>
DATA_ENCRYPTION_KEY=<openssl rand -base64 48>   # cifra os segredos de 2FA; NÃO troque depois
DOMAIN=app.seudominio.com.br
ACME_EMAIL=voce@seudominio.com.br               # avisos do Let's Encrypt

SMTP_HOST=email-smtp.sa-east-1.amazonaws.com
SMTP_PORT=587
SMTP_TLS=starttls
SMTP_USERNAME=...
SMTP_PASSWORD=...
SMTP_FROM=WorkEvent <nao-responda@seudominio.com.br>

BOOTSTRAP_ADMIN_EMAIL=voce@seudominio.com.br
BOOTSTRAP_ADMIN_PASSWORD=<senha forte temporária>
```

> Configure SPF, DKIM e DMARC do domínio remetente no provedor de e-mail; sem isso, os
> e-mails de confirmação e de senha tendem a cair no spam.

O arquivo de produção (`docker-compose.prod.yml`) já força: `APP_ENV=production`,
cookie `Secure`, Swagger desligado, CORS restrito ao domínio e **verificação em duas
etapas obrigatória para administradores**. A API se recusa a subir se algo essencial
estiver faltando (segredos curtos, SMTP ausente, URL sem HTTPS…).

## 2. Subir

```bash
docker compose -f docker-compose.yml -f docker-compose.prod.yml up -d --build
# ou: make prod-up
```

Na primeira subida o Caddy obtém o certificado (leva alguns segundos). Acompanhe com
`docker compose -f docker-compose.yml -f docker-compose.prod.yml logs -f caddy backend`.

## 3. Primeiro acesso

1. Entre em `https://DOMAIN` com o admin do `.env`.
2. A área administrativa pede a **verificação em duas etapas**: ative em *Minha conta*
   e guarde os códigos de recuperação.
3. Troque a senha (*Minha conta → Senha*) e **remova** `BOOTSTRAP_ADMIN_PASSWORD` do `.env`.

## Backups

O serviço `backup` roda `pg_dump` (formato custom) e compacta as fotos de perfil a cada
24 h, guardando 14 dias em `./backups` (`BACKUP_DIR`, `BACKUP_RETENTION_DAYS`,
`BACKUP_INTERVAL_SECONDS`).

```bash
make backup   # backup imediato
```

**Copie os backups para fora do servidor** (ex.: `rclone sync ./backups remote:workevent`
em um cron) — um backup no mesmo disco não protege contra perda da máquina.

### Restaurar

```bash
C="docker compose -f docker-compose.yml -f docker-compose.prod.yml"
$C stop backend
$C exec -T postgres sh -c 'pg_restore -U "$POSTGRES_USER" -d "$POSTGRES_DB" --clean --if-exists' \
  < backups/workevent-db-AAAAMMDDTHHMMSSZ.dump
$C run --rm -v "$PWD/backups:/b" --entrypoint sh backup -c 'tar -xzf /b/workevent-uploads-AAAAMMDDTHHMMSSZ.tar.gz -C /data'
$C start backend
```

Teste a restauração periodicamente em outra máquina.

## Atualizar

```bash
git pull
docker compose -f docker-compose.yml -f docker-compose.prod.yml up -d --build
```

As migrations rodam antes da API (serviço `migrate`); se falharem, a versão antiga
continua no ar.

## Escalar

Com mais de uma réplica da API, ative o Redis para o rate limit ser compartilhado:
`REDIS_URL=redis://redis:6379/0` e `--profile scale`. As notificações em tempo real são
por réplica (cada uma conhece suas conexões); o frontend mantém polling de reserva.

## Checklist de produção

- [ ] DNS apontando e certificado emitido (cadeado no navegador)
- [ ] E-mail de confirmação chegando na caixa de entrada (não no spam)
- [ ] Admin com 2FA ativo e senha do bootstrap removida do `.env`
- [ ] Backup gerado em `./backups` e cópia externa configurada
- [ ] Restauração testada
- [ ] Monitoramento (`--profile observability`) ou alertas externos de disponibilidade
