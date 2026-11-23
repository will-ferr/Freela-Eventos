// Package dashboard monta os indicadores de cada perfil.
package dashboard

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/will-ferr/Freela-Eventos/backend/internal/domain/shared"
	"github.com/will-ferr/Freela-Eventos/backend/internal/domain/staffing"
)

type MonthPoint struct {
	Month       string
	Freelancers int64
	Contractors int64
	Works       int64
	PaidCents   int64
}

type FreelancerStats struct {
	PendingApplications int64
	CompletedWorks      int64
	EarnedMonthCents    int64
	PendingCents        int64
	AvailabilitySlots   int64
	RatingAvg           float64
	RatingCount         int64
}

type ContractorStats struct {
	ActiveEvents        int64
	OpenOpportunities   int64
	PendingApplications int64
	HiredProfessionals  int64
	SpentMonthCents     int64
	PendingCents        int64
}

type AdminStats struct {
	Freelancers       int64
	Contractors       int64
	Events            int64
	CompletedWorks    int64
	PaidCents         int64
	OpenOpportunities int64
}

// Repo é a porta de consulta (leitura agregada); implementada em infrastructure/persistence.
type Repo interface {
	Freelancer(ctx context.Context, id uuid.UUID, monthStart time.Time) (FreelancerStats, error)
	Contractor(ctx context.Context, id uuid.UUID, monthStart time.Time) (ContractorStats, error)
	Admin(ctx context.Context) (AdminStats, error)
	Growth(ctx context.Context, months int) ([]MonthPoint, error)
}

type Service struct {
	repo    Repo
	workers staffing.WorkerRepository
	loc     *time.Location
	now     shared.Clock
}

func NewService(repo Repo, workers staffing.WorkerRepository, loc *time.Location) *Service {
	return &Service{repo: repo, workers: workers, loc: loc, now: shared.SystemClock}
}

func (s *Service) monthStart() time.Time {
	n := s.now().In(s.loc)
	return time.Date(n.Year(), n.Month(), 1, 0, 0, 0, 0, s.loc).UTC()
}

type FreelancerDashboard struct {
	Stats    FreelancerStats
	Upcoming []staffing.ScheduleItem
}

func (s *Service) Freelancer(ctx context.Context, actor shared.Actor) (*FreelancerDashboard, error) {
	st, err := s.repo.Freelancer(ctx, actor.UserID, s.monthStart())
	if err != nil {
		return nil, err
	}
	now := s.now()
	up, err := s.workers.Schedule(ctx, staffing.ScheduleFilter{FreelancerID: &actor.UserID, From: now, To: now.AddDate(0, 0, 60)})
	if err != nil {
		return nil, err
	}
	return &FreelancerDashboard{Stats: st, Upcoming: first(up, 5)}, nil
}

type ContractorDashboard struct {
	Stats    ContractorStats
	Upcoming []staffing.ScheduleItem
}

func (s *Service) Contractor(ctx context.Context, actor shared.Actor) (*ContractorDashboard, error) {
	st, err := s.repo.Contractor(ctx, actor.UserID, s.monthStart())
	if err != nil {
		return nil, err
	}
	now := s.now()
	up, err := s.workers.Schedule(ctx, staffing.ScheduleFilter{ContractorID: &actor.UserID, From: now, To: now.AddDate(0, 0, 30)})
	if err != nil {
		return nil, err
	}
	return &ContractorDashboard{Stats: st, Upcoming: first(up, 8)}, nil
}

type AdminDashboard struct {
	Stats  AdminStats
	Growth []MonthPoint
}

func (s *Service) Admin(ctx context.Context) (*AdminDashboard, error) {
	st, err := s.repo.Admin(ctx)
	if err != nil {
		return nil, err
	}
	g, err := s.repo.Growth(ctx, 12)
	return &AdminDashboard{Stats: st, Growth: g}, err
}

func first[T any](items []T, n int) []T {
	if len(items) > n {
		return items[:n]
	}
	return items
}
