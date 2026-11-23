-- Etapa 2 — Autenticação: usuários, perfis por papel e refresh tokens.

CREATE TABLE users (
    id            uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    email         citext      NOT NULL,
    password_hash text        NOT NULL,
    name          text        NOT NULL CHECK (char_length(btrim(name)) BETWEEN 2 AND 120),
    phone         text        CHECK (phone IS NULL OR char_length(phone) <= 30),
    role          text        NOT NULL CHECK (role IN ('admin', 'contractor', 'freelancer')),
    status        text        NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'suspended')),
    last_login_at timestamptz,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    deleted_at    timestamptz
);
CREATE UNIQUE INDEX ux_users_email ON users (email) WHERE deleted_at IS NULL;
CREATE INDEX ix_users_role_created ON users (role, created_at);
CREATE TRIGGER trg_users_updated_at BEFORE UPDATE ON users FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE freelancer_profiles (
    user_id      uuid        PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    bio          text        CHECK (bio IS NULL OR char_length(bio) <= 2000),
    city         text        CHECK (city IS NULL OR char_length(city) <= 120),
    state        char(2),
    photo_url    text        CHECK (photo_url IS NULL OR char_length(photo_url) <= 500),
    rating_avg   numeric(3, 2) NOT NULL DEFAULT 0 CHECK (rating_avg BETWEEN 0 AND 5),
    rating_count integer     NOT NULL DEFAULT 0 CHECK (rating_count >= 0),
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ix_freelancer_profiles_location ON freelancer_profiles (state, city);
CREATE TRIGGER trg_freelancer_profiles_updated_at BEFORE UPDATE ON freelancer_profiles
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE contractor_profiles (
    user_id      uuid        PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    company_name text        CHECK (company_name IS NULL OR char_length(company_name) <= 160),
    document     text        CHECK (document IS NULL OR document ~ '^[0-9]{11}$|^[0-9]{14}$'),
    city         text,
    state        char(2),
    rating_avg   numeric(3, 2) NOT NULL DEFAULT 0 CHECK (rating_avg BETWEEN 0 AND 5),
    rating_count integer     NOT NULL DEFAULT 0 CHECK (rating_count >= 0),
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now()
);
CREATE TRIGGER trg_contractor_profiles_updated_at BEFORE UPDATE ON contractor_profiles
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Refresh token: só o hash SHA-256 é guardado. family_id agrupa a cadeia de rotação;
-- reutilizar um token já trocado revoga a família inteira (ADR-0003).
CREATE TABLE refresh_tokens (
    id          uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    family_id   uuid        NOT NULL,
    token_hash  text        NOT NULL UNIQUE,
    expires_at  timestamptz NOT NULL,
    revoked_at  timestamptz,
    replaced_by uuid        REFERENCES refresh_tokens (id) ON DELETE SET NULL,
    user_agent  text,
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ix_refresh_tokens_user ON refresh_tokens (user_id);
CREATE INDEX ix_refresh_tokens_family ON refresh_tokens (family_id);
