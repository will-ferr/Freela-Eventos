// Package notify contém notificações aos usuários e a trilha de auditoria.
package notify

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/will-ferr/Freela-Eventos/backend/internal/domain/shared"
)

type Notification struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	Kind      string
	Title     string
	Body      string
	Link      *string
	ReadAt    *time.Time
	CreatedAt time.Time
}

type AuditEntry struct {
	ActorID    *uuid.UUID
	Action     string
	EntityType string
	EntityID   uuid.UUID
	Data       map[string]any
}

type NotificationRepository interface {
	Create(ctx context.Context, n *Notification) error
	List(ctx context.Context, userID uuid.UUID, unreadOnly bool, page shared.Page) ([]Notification, int64, error)
	UnreadCount(ctx context.Context, userID uuid.UUID) (int64, error)
	MarkRead(ctx context.Context, userID uuid.UUID, ids []uuid.UUID, at time.Time) error
	MarkAllRead(ctx context.Context, userID uuid.UUID, at time.Time) error
}

type AuditRepository interface {
	Record(ctx context.Context, e AuditEntry) error
}

// Notifier é a porta usada pelos casos de uso. Notificar nunca deve derrubar a operação principal.
type Notifier interface {
	Notify(ctx context.Context, userID uuid.UUID, kind, title, body, link string)
}

type Auditor interface {
	Record(ctx context.Context, actor uuid.UUID, action, entityType string, entityID uuid.UUID, data map[string]any) error
}
