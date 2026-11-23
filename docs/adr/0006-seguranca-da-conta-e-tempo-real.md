# ADR-0006 — Segurança da conta, tempo real e arquivos enviados

**Status:** aceito · **Data:** 2026-11-23

## Contexto
Para uso real faltavam: confirmação de e-mail, recuperação de senha, segundo fator para
contas sensíveis, avisos instantâneos (o freelancer precisa saber na hora que foi
aprovado) e foto de perfil sem depender de link externo.

## Decisões

### Tokens de uso único (`user_tokens`)
Uma tabela para verificação de e-mail (24 h), redefinição de senha (1 h), desafio de
login com 2FA (5 min) e códigos de recuperação. Só o **SHA-256** é guardado. O consumo é
um `UPDATE … WHERE used_at IS NULL AND expires_at > now() RETURNING *`: em requisições
simultâneas com o mesmo token, apenas uma vence. Novo pedido invalida o anterior e há
limite de 1 e-mail por minuto.

`POST /auth/forgot-password` responde **204 sempre** e envia o e-mail em segundo plano:
nem o conteúdo nem o tempo de resposta revelam se a conta existe.

### E-mail confirmado como pré-requisito
O claim `ev` do access token libera **publicar vagas** e **candidatar-se** (middleware
`RequireVerifiedEmail`). O resto do app funciona, com um aviso para confirmar. Após
confirmar, o cliente renova a sessão para receber o claim.

### Verificação em duas etapas (TOTP, RFC 6238)
- Implementação própria (HMAC-SHA1, 6 dígitos, 30 s, ±1 janela), testada com os vetores
  da RFC; compatível com qualquer app autenticador.
- Segredo **cifrado com AES-256-GCM** (`DATA_ENCRYPTION_KEY`): vazamento só do banco não
  revela os segredos.
- **Anti-replay**: guardamos o último contador usado; o mesmo código não serve duas vezes.
- Ativar exige a senha e um código válido; gera 10 códigos de recuperação (hash, uso
  único) e encerra as outras sessões.
- Login em duas etapas: a senha correta devolve só um desafio; a sessão nasce em
  `/auth/mfa`. O refresh token lembra se a sessão tem segundo fator (`refresh_tokens.mfa`
  → claim `mfa`).
- `MFA_REQUIRED_ADMIN=true` (padrão em produção) bloqueia `/admin/*` sem segundo fator.

### Notificações em tempo real (Server-Sent Events)
SSE em vez de WebSocket: o fluxo é só servidor → cliente, passa por proxies HTTP comuns
e o navegador reconecta. Como o `EventSource` não envia `Authorization`, o cliente troca
o access token por um **ticket de 1 minuto com audience própria** (não serve como access
token e vice-versa). O stream fica fora do access log e dos traces (o ticket vai na URL).
Hub em memória por usuário, com limite de conexões, envio não bloqueante e encerramento
no graceful shutdown. O frontend reconecta com backoff e mantém polling de reserva.

### Fotos de perfil
Upload multipart (até 5 MB; limite de corpo próprio só nessa rota). A imagem é
**decodificada e re-codificada** como JPEG 512×512: remove EXIF (localização), neutraliza
arquivos poliglotas (HTML/SVG disfarçados) e padroniza o tamanho. Dimensões são checadas
antes de decodificar (bombas de descompressão). Nome aleatório, servido com
`nosniff` e cache imutável; a foto antiga é apagada.

## Consequências
- Produção exige SMTP configurado (a configuração é validada no boot).
- Trocar `DATA_ENCRYPTION_KEY` invalida os 2FA ativos (usuários teriam de reconfigurar).
- Com várias réplicas, o tempo real é por réplica até haver um barramento (Redis pub/sub
  ou `LISTEN/NOTIFY`); o polling cobre a diferença.
