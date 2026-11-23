-- Etapa 3 — Habilidades, experiências, disponibilidade e estabelecimentos.

CREATE TABLE freelancer_skills (
    freelancer_id    uuid     NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    category_id      uuid     NOT NULL REFERENCES professional_categories (id),
    years_experience smallint NOT NULL DEFAULT 0 CHECK (years_experience BETWEEN 0 AND 60),
    PRIMARY KEY (freelancer_id, category_id)
);
CREATE INDEX ix_freelancer_skills_category ON freelancer_skills (category_id);

CREATE TABLE freelancer_experiences (
    id            uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    freelancer_id uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    title         text        NOT NULL CHECK (char_length(btrim(title)) BETWEEN 2 AND 120),
    company       text        CHECK (company IS NULL OR char_length(company) <= 120),
    description   text        CHECK (description IS NULL OR char_length(description) <= 1000),
    start_date    date        NOT NULL,
    end_date      date,
    created_at    timestamptz NOT NULL DEFAULT now(),
    CHECK (end_date IS NULL OR end_date >= start_date)
);
CREATE INDEX ix_freelancer_experiences_freelancer ON freelancer_experiences (freelancer_id);

-- Disponibilidade semanal recorrente. end_time <= start_time significa turno que vira a noite.
CREATE TABLE availabilities (
    id            uuid     PRIMARY KEY DEFAULT gen_random_uuid(),
    freelancer_id uuid     NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    weekday       smallint NOT NULL CHECK (weekday BETWEEN 0 AND 6),
    start_time    time     NOT NULL,
    end_time      time     NOT NULL,
    CHECK (start_time <> end_time)
);
CREATE INDEX ix_availabilities_freelancer ON availabilities (freelancer_id, weekday);

CREATE TABLE establishments (
    id            uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    contractor_id uuid        NOT NULL REFERENCES users (id),
    name          text        NOT NULL CHECK (char_length(btrim(name)) BETWEEN 2 AND 120),
    kind          text        NOT NULL CHECK (kind IN ('bar', 'pub', 'restaurant', 'nightclub', 'venue', 'festival', 'other')),
    phone         text,
    street        text        NOT NULL,
    number        text,
    district      text,
    city          text        NOT NULL,
    state         char(2)     NOT NULL,
    zip_code      text        CHECK (zip_code IS NULL OR zip_code ~ '^[0-9]{8}$'),
    latitude      numeric(9, 6) CHECK (latitude IS NULL OR latitude BETWEEN -90 AND 90),
    longitude     numeric(9, 6) CHECK (longitude IS NULL OR longitude BETWEEN -180 AND 180),
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    deleted_at    timestamptz
);
CREATE INDEX ix_establishments_contractor ON establishments (contractor_id) WHERE deleted_at IS NULL;
CREATE INDEX ix_establishments_location ON establishments (state, city) WHERE deleted_at IS NULL;
CREATE TRIGGER trg_establishments_updated_at BEFORE UPDATE ON establishments
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
