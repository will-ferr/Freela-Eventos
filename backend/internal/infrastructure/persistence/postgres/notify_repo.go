package postgres

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/will-ferr/Freela-Eventos/backend/internal/domain/notify"
	"github.com/will-ferr/Freela-Eventos/backend/internal/domain/shared"
)

type NotificationRepo struct{ base }

func NewNotificationRepo(db *gorm.DB) *NotificationRepo { return &NotificationRepo{base{db}} }

func (r *NotificationRepo) Create(ctx context.Context, n *notify.Notification) error {
	return r.conn(ctx).Table("notifications").Create(n).Error
}

func (r *NotificationRepo) List(ctx context.Context, userID uuid.UUID, unreadOnly bool, page shared.Page) ([]notify.Notification, int64, error) {
	q := r.conn(ctx).Table("notifications").Where("user_id = ?", userID)
	if unreadOnly {
		q = q.Where("read_at IS NULL")
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	p := page.Normalize()
	var out []notify.Notification
	return out, total, q.Order("created_at DESC").Limit(p.Limit).Offset(p.Offset).Find(&out).Error
}

func (r *NotificationRepo) UnreadCount(ctx context.Context, userID uuid.UUID) (int64, error) {
	var n int64
	return n, r.conn(ctx).Table("notifications").Where("user_id = ? AND read_at IS NULL", userID).Count(&n).Error
}

func (r *NotificationRepo) MarkRead(ctx context.Context, userID uuid.UUID, ids []uuid.UUID, at time.Time) error {
	if len(ids) == 0 {
		return nil
	}
	return r.conn(ctx).Table("notifications").Where("user_id = ? AND id IN ? AND read_at IS NULL", userID, ids).
		Update("read_at", at).Error
}

func (r *NotificationRepo) MarkAllRead(ctx context.Context, userID uuid.UUID, at time.Time) error {
	return r.conn(ctx).Table("notifications").Where("user_id = ? AND read_at IS NULL", userID).Update("read_at", at).Error
}

type AuditRepo struct{ base }

func NewAuditRepo(db *gorm.DB) *AuditRepo { return &AuditRepo{base{db}} }

func (r *AuditRepo) Record(ctx context.Context, e notify.AuditEntry) error {
	data, err := json.Marshal(e.Data)
	if err != nil {
		data = []byte("{}")
	}
	return r.conn(ctx).Exec(`INSERT INTO audit_logs (actor_id, action, entity_type, entity_id, data) VALUES (?, ?, ?, ?, ?)`,
		e.ActorID, e.Action, e.EntityType, e.EntityID, string(data)).Error
}
