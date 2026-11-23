package postgres

import (
	"context"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/will-ferr/Freela-Eventos/backend/internal/domain/identity"
)

type UserRepo struct{ base }

func NewUserRepo(db *gorm.DB) *UserRepo { return &UserRepo{base{db}} }

func (r *UserRepo) users(ctx context.Context) *gorm.DB {
	return r.conn(ctx).Table("users").Where("deleted_at IS NULL")
}

func (r *UserRepo) Create(ctx context.Context, u *identity.User) error {
	return translate(r.conn(ctx).Table("users").Create(u).Error, nil)
}

func (r *UserRepo) ByID(ctx context.Context, id uuid.UUID) (*identity.User, error) {
	var u identity.User
	err := r.users(ctx).Where("id = ?", id).Take(&u).Error
	return &u, translate(err, identity.ErrUserNotFound)
}

func (r *UserRepo) Lock(ctx context.Context, id uuid.UUID) (*identity.User, error) {
	var u identity.User
	err := forUpdate(r.users(ctx)).Where("id = ?", id).Take(&u).Error
	return &u, translate(err, identity.ErrUserNotFound)
}

func (r *UserRepo) ByEmail(ctx context.Context, email string) (*identity.User, error) {
	var u identity.User
	err := r.users(ctx).Where("email = ?", email).Take(&u).Error
	return &u, translate(err, identity.ErrUserNotFound)
}

func (r *UserRepo) Update(ctx context.Context, u *identity.User) error {
	return translate(r.conn(ctx).Table("users").Where("id = ?", u.ID).
		Select("name", "phone", "status", "password_hash", "last_login_at", "email_verified_at",
			"totp_secret", "totp_enabled_at", "totp_last_counter").Updates(u).Error, nil)
}

func (r *UserRepo) List(ctx context.Context, f identity.UserFilter) ([]identity.User, int64, error) {
	q := r.users(ctx)
	if f.Role != "" {
		q = q.Where("role = ?", f.Role)
	}
	if f.Status != "" {
		q = q.Where("status = ?", f.Status)
	}
	if f.Query != "" {
		like := "%" + f.Query + "%"
		q = q.Where("(name ILIKE ? OR email::text ILIKE ?)", like, like)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	p := f.Page.Normalize()
	var out []identity.User
	err := q.Order("created_at DESC").Limit(p.Limit).Offset(p.Offset).Find(&out).Error
	return out, total, err
}

func (r *UserRepo) AdminExists(ctx context.Context) (bool, error) {
	var n int64
	err := r.users(ctx).Where("role = 'admin'").Count(&n).Error
	return n > 0, err
}

type ProfileRepo struct{ base }

func NewProfileRepo(db *gorm.DB) *ProfileRepo { return &ProfileRepo{base{db}} }

var errProfileNotFound = identity.ErrUserNotFound

func (r *ProfileRepo) CreateFreelancer(ctx context.Context, p *identity.FreelancerProfile) error {
	return translate(r.conn(ctx).Table("freelancer_profiles").Create(p).Error, nil)
}

func (r *ProfileRepo) CreateContractor(ctx context.Context, p *identity.ContractorProfile) error {
	return translate(r.conn(ctx).Table("contractor_profiles").Create(p).Error, nil)
}

func (r *ProfileRepo) Freelancer(ctx context.Context, id uuid.UUID) (*identity.FreelancerProfile, error) {
	var p identity.FreelancerProfile
	err := r.conn(ctx).Table("freelancer_profiles").Where("user_id = ?", id).Take(&p).Error
	return &p, translate(err, errProfileNotFound)
}

func (r *ProfileRepo) Contractor(ctx context.Context, id uuid.UUID) (*identity.ContractorProfile, error) {
	var p identity.ContractorProfile
	err := r.conn(ctx).Table("contractor_profiles").Where("user_id = ?", id).Take(&p).Error
	return &p, translate(err, errProfileNotFound)
}

func (r *ProfileRepo) SaveFreelancer(ctx context.Context, p *identity.FreelancerProfile) error {
	return translate(r.conn(ctx).Table("freelancer_profiles").Where("user_id = ?", p.UserID).
		Select("bio", "city", "state", "photo_url").Updates(p).Error, nil)
}

func (r *ProfileRepo) SaveContractor(ctx context.Context, p *identity.ContractorProfile) error {
	return translate(r.conn(ctx).Table("contractor_profiles").Where("user_id = ?", p.UserID).
		Select("company_name", "document", "city", "state").Updates(p).Error, nil)
}

type TokenRepo struct{ base }

func NewTokenRepo(db *gorm.DB) *TokenRepo { return &TokenRepo{base{db}} }

func (r *TokenRepo) Create(ctx context.Context, t *identity.RefreshToken) error {
	return r.conn(ctx).Table("refresh_tokens").Create(t).Error
}

func (r *TokenRepo) ByHash(ctx context.Context, hash string) (*identity.RefreshToken, error) {
	var t identity.RefreshToken
	err := forUpdate(r.conn(ctx).Table("refresh_tokens")).Where("token_hash = ?", hash).Take(&t).Error
	return &t, translate(err, identity.ErrSessionInvalid)
}

func (r *TokenRepo) MarkRotated(ctx context.Context, id, replacedBy uuid.UUID, at time.Time) error {
	return r.conn(ctx).Table("refresh_tokens").Where("id = ?", id).
		Updates(map[string]any{"revoked_at": at, "replaced_by": replacedBy}).Error
}

func (r *TokenRepo) RevokeFamily(ctx context.Context, family uuid.UUID, at time.Time) error {
	return r.conn(ctx).Table("refresh_tokens").Where("family_id = ? AND revoked_at IS NULL", family).
		Update("revoked_at", at).Error
}

func (r *TokenRepo) RevokeAllForUser(ctx context.Context, userID uuid.UUID, at time.Time) error {
	return r.conn(ctx).Table("refresh_tokens").Where("user_id = ? AND revoked_at IS NULL", userID).
		Update("revoked_at", at).Error
}

type UserTokenRepo struct{ base }

func NewUserTokenRepo(db *gorm.DB) *UserTokenRepo { return &UserTokenRepo{base{db}} }

func (r *UserTokenRepo) tokens(ctx context.Context) *gorm.DB { return r.conn(ctx).Table("user_tokens") }

func (r *UserTokenRepo) Create(ctx context.Context, t *identity.UserToken) error {
	return translate(r.tokens(ctx).Create(t).Error, nil)
}

func (r *UserTokenRepo) Find(ctx context.Context, purpose, hash string, now time.Time) (*identity.UserToken, error) {
	var t identity.UserToken
	err := r.tokens(ctx).Where("purpose = ? AND token_hash = ? AND used_at IS NULL AND expires_at > ?", purpose, hash, now).
		Take(&t).Error
	return &t, translate(err, identity.ErrTokenInvalid)
}

// Consume usa UPDATE ... WHERE used_at IS NULL RETURNING: em requisições simultâneas
// com o mesmo token, só uma encontra a linha ainda não usada.
func (r *UserTokenRepo) Consume(ctx context.Context, purpose, hash string, now time.Time) (*identity.UserToken, error) {
	return r.consume(ctx, "purpose = ? AND token_hash = ?", now, purpose, hash)
}

func (r *UserTokenRepo) ConsumeForUser(ctx context.Context, userID uuid.UUID, purpose, hash string, now time.Time) (*identity.UserToken, error) {
	return r.consume(ctx, "user_id = ? AND purpose = ? AND token_hash = ?", now, userID, purpose, hash)
}

func (r *UserTokenRepo) consume(ctx context.Context, where string, now time.Time, args ...any) (*identity.UserToken, error) {
	var out []identity.UserToken
	params := append([]any{now}, args...)
	params = append(params, now)
	err := r.conn(ctx).Raw(`UPDATE user_tokens SET used_at = ? WHERE `+where+
		` AND used_at IS NULL AND expires_at > ? RETURNING *`, params...).Scan(&out).Error
	if err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, identity.ErrTokenInvalid
	}
	return &out[0], nil
}

func (r *UserTokenRepo) Invalidate(ctx context.Context, userID uuid.UUID, purpose string, now time.Time) error {
	return r.tokens(ctx).Where("user_id = ? AND purpose = ? AND used_at IS NULL", userID, purpose).
		Update("used_at", now).Error
}

func (r *UserTokenRepo) CountValid(ctx context.Context, userID uuid.UUID, purpose string, now time.Time) (int64, error) {
	var n int64
	err := r.tokens(ctx).Where("user_id = ? AND purpose = ? AND used_at IS NULL AND expires_at > ?", userID, purpose, now).
		Count(&n).Error
	return n, err
}

func (r *UserTokenRepo) LatestCreatedAt(ctx context.Context, userID uuid.UUID, purpose string) (*time.Time, error) {
	var t []time.Time
	err := r.tokens(ctx).Where("user_id = ? AND purpose = ?", userID, purpose).
		Order("created_at DESC").Limit(1).Pluck("created_at", &t).Error
	if err != nil || len(t) == 0 {
		return nil, err
	}
	return &t[0], nil
}
