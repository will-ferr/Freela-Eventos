package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/will-ferr/Freela-Eventos/backend/internal/domain/shared"
)

type txKey struct{}

// Transactor implementa shared.Transactor guardando a transação no contexto.
type Transactor struct{ db *gorm.DB }

func NewTransactor(db *gorm.DB) *Transactor { return &Transactor{db: db} }

func (t *Transactor) WithinTx(ctx context.Context, fn func(ctx context.Context) error) error {
	if _, ok := ctx.Value(txKey{}).(*gorm.DB); ok {
		return fn(ctx) // já está numa transação: participa dela
	}
	return t.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return fn(context.WithValue(ctx, txKey{}, tx))
	})
}

// base é embutido nos repositórios: conn() usa a transação do contexto, se houver.
type base struct{ db *gorm.DB }

func (b base) conn(ctx context.Context) *gorm.DB {
	if tx, ok := ctx.Value(txKey{}).(*gorm.DB); ok {
		return tx.WithContext(ctx)
	}
	return b.db.WithContext(ctx)
}

func forUpdate(db *gorm.DB) *gorm.DB { return db.Clauses(clause.Locking{Strength: "UPDATE"}) }

// translate converte erros do PostgreSQL em erros de domínio. Restrições do banco
// (unique, exclusion, check) são a última linha de defesa das regras de negócio.
func translate(err error, notFound error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return notFound
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		switch pg.Code {
		case "23505": // unique_violation
			switch pg.ConstraintName {
			case "uq_applications_opportunity_freelancer":
				return shared.NewConflict("ALREADY_APPLIED", "Você já se candidatou a esta vaga.").Wrap(err)
			case "uq_reviews_worker_reviewer":
				return shared.NewConflict("ALREADY_REVIEWED", "Você já avaliou este trabalho.").Wrap(err)
			case "ux_users_email":
				return shared.NewConflict("EMAIL_TAKEN", "Já existe uma conta com este e-mail.").Wrap(err)
			}
			return shared.NewConflict("CONFLICT", "Registro duplicado.").Wrap(err)
		case "23P01": // exclusion_violation — conflito de horário garantido pelo banco
			return shared.NewConflict("SCHEDULE_CONFLICT", "O freelancer já tem um trabalho confirmado nesse horário.").Wrap(err)
		case "23514": // check_violation
			return shared.NewValidation("CONSTRAINT_VIOLATION", "Dados inválidos para esta operação.").Wrap(err)
		case "23503": // foreign_key_violation
			return shared.NewValidation("INVALID_REFERENCE", "Referência a um registro inexistente.").Wrap(err)
		}
	}
	return err
}
