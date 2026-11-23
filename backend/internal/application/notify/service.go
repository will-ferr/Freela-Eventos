// Package notify implementa as notificações (porta Notifier) e a auditoria.
package notify

import (
	"context"
	"log/slog"

	"github.com/google/uuid"

	domain "github.com/will-ferr/Freela-Eventos/backend/internal/domain/notify"
	"github.com/will-ferr/Freela-Eventos/backend/internal/domain/shared"
	"github.com/will-ferr/Freela-Eventos/backend/internal/domain/text"
)

type Service struct {
	repo    domain.NotificationRepository
	audit   domain.AuditRepository
	log     *slog.Logger
	now     shared.Clock
	publish func(userID uuid.UUID, n domain.Notification)
}

// OnCreated registra quem recebe as notificações recém-gravadas (stream em tempo real).
func (s *Service) OnCreated(f func(userID uuid.UUID, n domain.Notification)) { s.publish = f }

func NewService(repo domain.NotificationRepository, audit domain.AuditRepository, log *slog.Logger) *Service {
	return &Service{repo: repo, audit: audit, log: log, now: shared.SystemClock}
}

// Notify grava a notificação. Falhas são registradas em log e nunca derrubam a
// operação principal (por isso os casos de uso notificam depois do commit).
func (s *Service) Notify(ctx context.Context, userID uuid.UUID, kind, title, body, link string) {
	n := &domain.Notification{ID: uuid.New(), UserID: userID, Kind: kind, Title: title, Body: body, Link: text.Ptr(link)}
	if err := s.repo.Create(ctx, n); err != nil {
		s.log.WarnContext(ctx, "falha ao gravar notificação", slog.String("kind", kind), slog.Any("error", err))
		return
	}
	if s.publish != nil {
		s.publish(userID, *n)
	}
}

func (s *Service) Record(ctx context.Context, actor uuid.UUID, action, entityType string, entityID uuid.UUID, data map[string]any) error {
	var a *uuid.UUID
	if actor != uuid.Nil {
		a = &actor
	}
	return s.audit.Record(ctx, domain.AuditEntry{ActorID: a, Action: action, EntityType: entityType, EntityID: entityID, Data: data})
}

func (s *Service) List(ctx context.Context, actor shared.Actor, unreadOnly bool, page shared.Page) ([]domain.Notification, int64, error) {
	return s.repo.List(ctx, actor.UserID, unreadOnly, page)
}

func (s *Service) UnreadCount(ctx context.Context, actor shared.Actor) (int64, error) {
	return s.repo.UnreadCount(ctx, actor.UserID)
}

func (s *Service) MarkRead(ctx context.Context, actor shared.Actor, ids []uuid.UUID) error {
	return s.repo.MarkRead(ctx, actor.UserID, ids, s.now())
}

func (s *Service) MarkAllRead(ctx context.Context, actor shared.Actor) error {
	return s.repo.MarkAllRead(ctx, actor.UserID, s.now())
}

// Outbox acumula notificações durante uma transação e só as envia após o commit.
type Outbox struct {
	items []func(ctx context.Context)
}

func (o *Outbox) Add(n domain.Notifier, userID uuid.UUID, kind, title, body, link string) {
	o.items = append(o.items, func(ctx context.Context) { n.Notify(ctx, userID, kind, title, body, link) })
}

func (o *Outbox) Flush(ctx context.Context) {
	for _, f := range o.items {
		f(ctx)
	}
	o.items = nil
}
