# Revisão de segurança — WorkEvent

Revisão feita ao concluir a Etapa 8 (2026-11-23), cobrindo a API, o frontend e a
infraestrutura do `docker-compose`. Cada item aponta onde o controle está e como é testado.

## Autenticação e sessão

| Controle | Onde | Teste |
|---|---|---|
| Senhas com bcrypt (custo 12); 8–72 caracteres, letra + número | `infrastructure/security`, `domain/identity` | unitário |
| Login com tempo constante para e-mail inexistente (comparação "dummy") | `application/identity.Login` | — |
| Mensagem única para e-mail/senha errados (sem enumeração de contas) | `identity.ErrInvalidCredentials` | integração |
| JWT HS256 com algoritmo fixo, `iss` e `exp` obrigatórios; segredo ≥ 32 caracteres validado no boot | `security.TokenIssuer`, `config` | unitário |
| Access token de 15 min **só em memória** no navegador | `frontend/src/services/http.ts` | `http.spec.ts` |
| Refresh token opaco em cookie `httpOnly; SameSite=Strict; Path=/api/v1/auth`; `Secure` obrigatório em produção | `handler/auth.go`, `config` | integração |
| Banco guarda só o SHA-256 do refresh token; rotação a cada uso; reuso revoga a família inteira | `application/identity.Refresh` | integração |
| Troca de senha e suspensão encerram todas as sessões | `ChangePassword`, `SetUserStatus` | integração |
| Rate limit estrito (10/min por IP) em login e cadastro, além do limite global | `router.go` | — |

## Autorização

- **RBAC por rota** (`middleware.RequireRole`) e **checagem de dono em cada caso de uso**:
  um contratante que tenta acessar evento, vaga, candidatura, escala ou pagamento de outro
  recebe `404` (não confirma que o recurso existe). Teste: `TestFlow_OwnershipIsolation`.
- Cadastro público só cria `freelancer` ou `contractor`; admin vem do bootstrap.
- Admin não pode suspender a si mesmo nem outro admin.
- **Dados de contato** (e-mail/telefone) do freelancer só aparecem para ele, para o admin e
  para contratantes com quem já tem escala. Teste: `TestFlow_PrivacyOfContactData`.
- O RBAC do frontend é só navegação; toda decisão é refeita na API
  (`router/guard.spec.ts` cobre a navegação).

## Entrada e saída

- Validação em duas camadas: `binding` no handler (formato) e regras no domínio.
  Erros de validação voltam com o campo, sem detalhes internos.
- Erros internos nunca expõem mensagem original (`response.Body`); o cliente recebe um
  código de suporte (`X-Request-ID`) para correlacionar com logs e traces.
- Corpo limitado a **1 MB** na API (`middleware.BodyLimit`, 413) e no Nginx.
- Paginação limitada a 100 itens por página.
- SQL sempre parametrizado (GORM); colunas de ordenação/agrupamento vêm de listas fixas.
- `photo_url` aceita só `https://`; renderizada com `referrerpolicy="no-referrer"`.
- Vue escapa toda interpolação; não há `v-html` no projeto.

## Cabeçalhos e transporte

- Nginx: CSP (`script-src 'self'`, `frame-ancestors 'none'`, imagens `https:` para fotos
  de perfil), `X-Content-Type-Options`, `Referrer-Policy`, `Permissions-Policy`.
- API: CSP `default-src 'none'`, `X-Frame-Options: DENY`, `Cache-Control: no-store` nas
  respostas de sessão.
- Frontend e API na mesma origem; CORS restrito às origens configuradas (dev).
- `/metrics` fica fora de `/api` e não é exposto pelo Nginx.
- Portas de banco, API e ferramentas de observabilidade ligadas só em `127.0.0.1`.

## Auditoria e privacidade

- `audit_logs` registra ações sensíveis (suspensão, reuso de token, cancelamentos,
  pagamentos) e é imutável por trigger.
- Logs não registram corpo de requisição, senhas, tokens nem valores de parâmetros SQL.
- Exclusão de estabelecimentos é lógica (preserva histórico financeiro).

## Riscos aceitos / próximos passos

| Item | Situação |
|---|---|
| Sem verificação de e-mail nem recuperação de senha | depende de serviço de e-mail (fora do escopo atual) |
| Sem 2FA para admin | recomendado antes de produção |
| Rate limit em memória (por instância) | suficiente para 1 réplica; usar Redis ao escalar horizontalmente |
| Notificações por polling (30 s) | SSE/WebSocket planejado |
| `BOOTSTRAP_ADMIN_PASSWORD` no `.env` | trocar a senha no primeiro acesso e remover a variável |
| Fotos por link externo (sem upload) | evita armazenar arquivos; o link é exibido como imagem pública |
