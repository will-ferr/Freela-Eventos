-- Etapas 5 e 6 — Presença, pagamentos e avaliações.

CREATE TABLE attendances (
    id              uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    event_worker_id uuid        NOT NULL UNIQUE REFERENCES event_workers (id) ON DELETE CASCADE,
    check_in_at     timestamptz,
    check_out_at    timestamptz,
    status          text        NOT NULL DEFAULT 'pending'
                    CHECK (status IN ('pending', 'present', 'late', 'absent')),
    late_minutes    integer     NOT NULL DEFAULT 0 CHECK (late_minutes >= 0),
    -- Preparado para check-in por QR Code e geolocalização (fase futura).
    method          text        NOT NULL DEFAULT 'manual' CHECK (method IN ('manual', 'qr_code', 'geolocation')),
    latitude        numeric(9, 6),
    longitude       numeric(9, 6),
    confirmed_by    uuid        REFERENCES users (id),
    confirmed_at    timestamptz,
    notes           text        CHECK (notes IS NULL OR char_length(notes) <= 1000),
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    CHECK (check_out_at IS NULL OR (check_in_at IS NOT NULL AND check_out_at > check_in_at))
);
CREATE TRIGGER trg_attendances_updated_at BEFORE UPDATE ON attendances
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Regra: todo pagamento está vinculado a um trabalho (event_worker).
CREATE TABLE payments (
    id              uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    event_worker_id uuid        NOT NULL REFERENCES event_workers (id),
    amount_cents    bigint      NOT NULL CHECK (amount_cents > 0),
    status          text        NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'paid', 'cancelled')),
    method          text        CHECK (method IS NULL OR method IN ('pix', 'cash', 'bank_transfer', 'other')),
    due_date        date,
    paid_at         timestamptz,
    notes           text        CHECK (notes IS NULL OR char_length(notes) <= 1000),
    created_by      uuid        NOT NULL REFERENCES users (id),
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    CHECK ((status = 'paid') = (paid_at IS NOT NULL))
);
CREATE INDEX ix_payments_worker ON payments (event_worker_id);
CREATE INDEX ix_payments_status_paid_at ON payments (status, paid_at);
CREATE TRIGGER trg_payments_updated_at BEFORE UPDATE ON payments FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Regra: só quem participou de um trabalho concluído avalia, uma vez em cada direção.
CREATE TABLE reviews (
    id              uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    event_worker_id uuid        NOT NULL REFERENCES event_workers (id),
    reviewer_id     uuid        NOT NULL REFERENCES users (id),
    reviewee_id     uuid        NOT NULL REFERENCES users (id),
    rating          smallint    NOT NULL CHECK (rating BETWEEN 1 AND 5),
    comment         text        CHECK (comment IS NULL OR char_length(comment) <= 1000),
    created_at      timestamptz NOT NULL DEFAULT now(),
    CHECK (reviewer_id <> reviewee_id),
    CONSTRAINT uq_reviews_worker_reviewer UNIQUE (event_worker_id, reviewer_id)
);
CREATE INDEX ix_reviews_reviewee ON reviews (reviewee_id, created_at DESC);
