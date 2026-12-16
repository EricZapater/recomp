package auth

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"recomp/backend/internal/settings"
)

var (
	ErrUserExists       = errors.New("ja existeix un usuari amb aquest correu")
	ErrSetupAlreadyDone = errors.New("el sistema ja està inicialitzat")
	ErrInvalidCreds     = errors.New("correu o contrasenya incorrectes")
	ErrUserInactive     = errors.New("aquest compte està desactivat")
	ErrInvalidRefresh   = errors.New("refresh token invàlid o caducat")
)

// User represents an authenticated user record.
type User struct {
	ID        string    `json:"id"`
	Email     string    `json:"email"`
	Name      string    `json:"name"`
	Role      string    `json:"role"`
	IsActive  bool      `json:"is_active"`
	CreatedAt time.Time `json:"created_at"`
}

type userWithPassword struct {
	User
	PasswordHash string
}

// Repository handles persistence for auth, users bootstrap, and refresh tokens.
type Repository struct {
	db *sql.DB
}

// NewRepository creates an auth Repository.
func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) CountUsers(ctx context.Context) (int, error) {
	var count int
	err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&count)
	return count, err
}

func (r *Repository) CreateMasterTx(ctx context.Context, email, name, passwordHash, assetsDir string, importOpts settings.ImportDefaultsOptions) (*User, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	// Prevent concurrent setup races
	if _, err := tx.ExecContext(ctx, `LOCK TABLE users IN SHARE ROW EXCLUSIVE MODE`); err != nil {
		return nil, err
	}
	var count int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&count); err != nil {
		return nil, err
	}
	if count > 0 {
		return nil, ErrSetupAlreadyDone
	}

	var u User
	err = tx.QueryRowContext(ctx, `
		INSERT INTO users (email, name, password_hash, role, is_active)
		VALUES ($1, $2, $3, 'master', TRUE)
		RETURNING id::text, email, name, role, is_active, created_at`,
		strings.ToLower(strings.TrimSpace(email)), strings.TrimSpace(name), passwordHash,
	).Scan(&u.ID, &u.Email, &u.Name, &u.Role, &u.IsActive, &u.CreatedAt)
	if err != nil {
		return nil, err
	}

	if _, err := tx.ExecContext(ctx, `INSERT INTO user_settings (user_id) VALUES ($1)`, u.ID); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO user_integrations (user_id) VALUES ($1)`, u.ID); err != nil {
		return nil, err
	}

	if importOpts.AnySelected() {
		if _, err := settings.ImportDefaultsTx(ctx, tx, assetsDir, u.ID, importOpts); err != nil {
			return nil, err
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &u, nil
}

func (r *Repository) FindByEmail(ctx context.Context, email string) (*userWithPassword, error) {
	var u userWithPassword
	err := r.db.QueryRowContext(ctx, `
		SELECT id::text, email, name, role, is_active, created_at, password_hash
		FROM users
		WHERE LOWER(email) = LOWER($1)`,
		strings.TrimSpace(email),
	).Scan(&u.ID, &u.Email, &u.Name, &u.Role, &u.IsActive, &u.CreatedAt, &u.PasswordHash)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrInvalidCreds
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func (r *Repository) FindByID(ctx context.Context, userID string) (*User, error) {
	var u User
	err := r.db.QueryRowContext(ctx, `
		SELECT id::text, email, name, role, is_active, created_at
		FROM users
		WHERE id = $1`,
		userID,
	).Scan(&u.ID, &u.Email, &u.Name, &u.Role, &u.IsActive, &u.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func (r *Repository) FindPasswordHashByID(ctx context.Context, userID string) (string, error) {
	var hash string
	err := r.db.QueryRowContext(ctx, `SELECT password_hash FROM users WHERE id = $1`, userID).Scan(&hash)
	return hash, err
}

func (r *Repository) UpdatePasswordAndRevokeTokens(ctx context.Context, userID, newHash string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `UPDATE users SET password_hash = $2, updated_at = NOW() WHERE id = $1`, userID, newHash); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE refresh_tokens SET revoked_at = NOW() WHERE user_id = $1 AND revoked_at IS NULL`, userID); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *Repository) SaveRefreshToken(ctx context.Context, userID, tokenHash string, expiresAt time.Time) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO refresh_tokens (user_id, token_hash, expires_at)
		VALUES ($1, $2, $3)`,
		userID, tokenHash, expiresAt,
	)
	return err
}

func (r *Repository) RotateRefreshToken(ctx context.Context, oldHash, newHash string, newExpiresAt time.Time) (*User, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	var tokenID string
	var u User
	var expiresAt time.Time
	var revokedAt sql.NullTime

	err = tx.QueryRowContext(ctx, `
		SELECT rt.id::text, rt.expires_at, rt.revoked_at,
		       u.id::text, u.email, u.name, u.role, u.is_active, u.created_at
		FROM refresh_tokens rt
		JOIN users u ON u.id = rt.user_id
		WHERE rt.token_hash = $1
		FOR UPDATE`,
		oldHash,
	).Scan(&tokenID, &expiresAt, &revokedAt, &u.ID, &u.Email, &u.Name, &u.Role, &u.IsActive, &u.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrInvalidRefresh
	}
	if err != nil {
		return nil, err
	}

	if revokedAt.Valid || time.Now().After(expiresAt) {
		return nil, ErrInvalidRefresh
	}
	if !u.IsActive {
		return nil, ErrUserInactive
	}

	if _, err := tx.ExecContext(ctx, `UPDATE refresh_tokens SET revoked_at = NOW() WHERE id = $1`, tokenID); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO refresh_tokens (user_id, token_hash, expires_at)
		VALUES ($1, $2, $3)`,
		u.ID, newHash, newExpiresAt,
	); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &u, nil
}

func (r *Repository) RevokeRefreshToken(ctx context.Context, tokenHash string) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE refresh_tokens SET revoked_at = NOW()
		WHERE token_hash = $1 AND revoked_at IS NULL`,
		tokenHash,
	)
	return err
}
