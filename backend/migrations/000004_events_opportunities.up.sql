-- Etapa 4 — Eventos, oportunidades, candidaturas e escala (event_workers).

CREATE TABLE events (
    id               uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    establishment_id uuid        NOT NULL REFERENCES establishments (id),
    name             text        NOT NULL CHECK (char_length(btrim(name)) BETWEEN 2 AND 160),
    description      text        CHECK (description IS NULL OR char_length(description) <= 4000),
    starts_at        timestamptz NOT NULL,
    ends_at          timestamptz NOT NULL,
    status           text        NOT NULL DEFAULT 'scheduled'
                     CHECK (status IN ('scheduled', 'in_progress', 'completed', 'cancelled')),
    cancel_reason    text,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    deleted_at       timestamptz,
    CHECK (ends_at > starts_at),
    CHECK (ends_at - starts_at <= interval '72 hours'),
    CHECK (status <> 'cancelled' OR cancel_reason IS NOT NULL)
);
CREATE INDEX ix_events_establishment_starts ON events (establishment_id, starts_at) WHERE deleted_at IS NULL;
CREATE INDEX ix_events_starts ON events (starts_at) WHERE deleted_at IS NULL;
CREATE TRIGGER trg_events_updated_at BEFORE UPDATE ON events FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE opportunities (
    id                   uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    event_id             uuid        NOT NULL REFERENCES events (id),
    category_id          uuid        NOT NULL REFERENCES professional_categories (id),
    title                text        NOT NULL CHECK (char_length(btrim(title)) BETWEEN 3 AND 160),
    description          text        NOT NULL CHECK (char_length(description) <= 4000),
    requirements         text        CHECK (requirements IS NULL OR char_length(requirements) <= 2000),
    additional_info      text        CHECK (additional_info IS NULL OR char_length(additional_info) <= 2000),
    slots                integer     NOT NULL CHECK (slots BETWEEN 1 AND 500),
    pay_amount_cents     bigint      NOT NULL CHECK (pay_amount_cents >= 0),
    pay_type             text        NOT NULL CHECK (pay_type IN ('hourly', 'daily', 'fixed')),
    -- Turno da vaga: pode ser diferente do horário do evento (montagem chega antes).
    starts_at            timestamptz NOT NULL,
    ends_at              timestamptz NOT NULL,
    application_deadline timestamptz NOT NULL,
    status               text        NOT NULL DEFAULT 'open'
                         CHECK (status IN ('open', 'under_review', 'filled', 'in_progress', 'completed', 'cancelled')),
    cancel_reason        text,
    created_at           timestamptz NOT NULL DEFAULT now(),
    updated_at           timestamptz NOT NULL DEFAULT now(),
    deleted_at           timestamptz,
    CHECK (ends_at > starts_at),
    CHECK (application_deadline <= starts_at),
    CHECK (status <> 'cancelled' OR cancel_reason IS NOT NULL)
);
CREATE INDEX ix_opportunities_search ON opportunities (status, starts_at) WHERE deleted_at IS NULL;
CREATE INDEX ix_opportunities_event ON opportunities (event_id);
CREATE INDEX ix_opportunities_category ON opportunities (category_id);
CREATE TRIGGER trg_opportunities_updated_at BEFORE UPDATE ON opportunities
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE applications (
    id             uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    opportunity_id uuid        NOT NULL REFERENCES opportunities (id),
    freelancer_id  uuid        NOT NULL REFERENCES users (id),
    status         text        NOT NULL DEFAULT 'pending'
                   CHECK (status IN ('pending', 'approved', 'rejected', 'withdrawn', 'cancelled')),
    message        text        CHECK (message IS NULL OR char_length(message) <= 1000),
    decided_at     timestamptz,
    decided_by     uuid        REFERENCES users (id),
    decision_note  text,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    -- Regra: sem candidatura duplicada na mesma vaga.
    CONSTRAINT uq_applications_opportunity_freelancer UNIQUE (opportunity_id, freelancer_id)
);
CREATE INDEX ix_applications_freelancer ON applications (freelancer_id, created_at DESC);
CREATE INDEX ix_applications_opportunity_status ON applications (opportunity_id, status);
CREATE TRIGGER trg_applications_updated_at BEFORE UPDATE ON applications
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Escala: só nasce de candidatura aprovada. O turno é copiado da vaga para que a
-- exclusion constraint impeça, no banco, dois trabalhos sobrepostos do mesmo freelancer.
CREATE TABLE event_workers (
    id             uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    application_id uuid        NOT NULL UNIQUE REFERENCES applications (id),
    opportunity_id uuid        NOT NULL REFERENCES opportunities (id),
    event_id       uuid        NOT NULL REFERENCES events (id),
    freelancer_id  uuid        NOT NULL REFERENCES users (id),
    starts_at      timestamptz NOT NULL,
    ends_at        timestamptz NOT NULL,
    status         text        NOT NULL DEFAULT 'confirmed'
                   CHECK (status IN ('confirmed', 'completed', 'no_show', 'cancelled')),
    cancel_reason  text,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    CHECK (ends_at > starts_at),
    CONSTRAINT ex_event_workers_no_overlap EXCLUDE USING gist (
        freelancer_id WITH =,
        tstzrange(starts_at, ends_at, '[)') WITH &&
    ) WHERE (status IN ('confirmed', 'completed'))
);
CREATE INDEX ix_event_workers_event ON event_workers (event_id);
CREATE INDEX ix_event_workers_freelancer_starts ON event_workers (freelancer_id, starts_at);
CREATE INDEX ix_event_workers_opportunity ON event_workers (opportunity_id) WHERE status IN ('confirmed', 'completed');
CREATE TRIGGER trg_event_workers_updated_at BEFORE UPDATE ON event_workers
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
