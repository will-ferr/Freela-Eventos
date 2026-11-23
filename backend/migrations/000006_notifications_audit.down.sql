DROP TRIGGER IF EXISTS trg_audit_logs_immutable ON audit_logs;
DROP FUNCTION IF EXISTS prevent_audit_change();
DROP TABLE IF EXISTS audit_logs;
DROP TABLE IF EXISTS notifications;
