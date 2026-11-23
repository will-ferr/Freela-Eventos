-- Etapa 9: verificação de e-mail, redefinição de senha e autenticação em dois fatores (TOTP).

ALTER TABLE users
    ADD COLUMN email_verified_at timestamptz,
    ADD COLUMN totp_secret       text,             -- cifrado (AES-GCM) pela aplicação
    ADD COLUMN totp_enabled_at   timestamptz,
    ADD COLUMN totp_last_counter bigint NOT NULL DEFAULT 0, -- impede reutilizar o mesmo código
    ADD CONSTRAINT ck_users_totp_enabled_has_secret CHECK (totp_enabled_at IS NULL OR totp_secret IS NOT NULL);

-- Contas criadas antes desta etapa já estavam em uso: consideradas verificadas.
UPDATE users SET email_verified_at = created_at;

-- Sessões lembram se foram abertas com segundo fator (o refresh preserva isso).
ALTER TABLE refresh_tokens ADD COLUMN mfa boolean NOT NULL DEFAULT false;

-- Tokens de uso único enviados por e-mail ou usados no login em duas etapas.
-- Só o hash SHA-256 é guardado; used_at marca o consumo (atômico, ver UserTokenRepo.Consume).
CREATE TABLE user_tokens (
    id          uuid PRIMARY KEY,
    user_id     uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    purpose     text        NOT NULL CHECK (purpose IN ('email_verify', 'password_reset', 'mfa_login', 'mfa_recovery')),
    token_hash  text        NOT NULL UNIQUE,
    expires_at  timestamptz NOT NULL,
    used_at     timestamptz,
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ix_user_tokens_user_purpose ON user_tokens (user_id, purpose) WHERE used_at IS NULL;
