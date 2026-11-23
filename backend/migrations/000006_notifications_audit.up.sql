-- Etapa 7 — Notificações e trilha de auditoria.

CREATE TABLE notifications (
    id         uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind       text        NOT NULL,
    title      text        NOT NULL,
    body       text        NOT NULL DEFAULT '',
    link       text,
    read_at    timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ix_notifications_user_unread ON notifications (user_id, created_at DESC) WHERE read_at IS NULL;
CREATE INDEX ix_notifications_user ON notifications (user_id, created_at DESC);

-- Registro imutável de ações relevantes (cancelamentos, decisões, pagamentos, suspensões).
CREATE TABLE audit_logs (
    id          bigserial   PRIMARY KEY,
    actor_id    uuid        REFERENCES users (id),
    action      text        NOT NULL,
    entity_type text        NOT NULL,
    entity_id   uuid        NOT NULL,
    data        jsonb       NOT NULL DEFAULT '{}',
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ix_audit_logs_entity ON audit_logs (entity_type, entity_id, created_at);

CREATE OR REPLACE FUNCTION prevent_audit_change() RETURNS trigger AS $$
BEGIN
    RAISE EXCEPTION 'audit_logs é somente inserção';
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_audit_logs_immutable BEFORE UPDATE OR DELETE ON audit_logs
    FOR EACH ROW EXECUTE FUNCTION prevent_audit_change();
