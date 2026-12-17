package webpush

import (
	"context"
	"database/sql"
	"errors"
)

// Repository persists VAPID system settings, Web Push subscriptions, and notification deduplication logs.
type Repository struct {
	db *sql.DB
}

// NewRepository creates a webpush Repository.
func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) GetSystemSetting(ctx context.Context, key string) ([]byte, error) {
	var raw []byte
	err := r.db.QueryRowContext(ctx, `SELECT value FROM system_settings WHERE key = $1`, key).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return raw, nil
}

func (r *Repository) UpsertSystemSetting(ctx context.Context, key string, value []byte) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO system_settings (key, value, updated_at)
		VALUES ($1, $2::jsonb, NOW())
		ON CONFLICT (key) DO UPDATE SET
			value = EXCLUDED.value,
			updated_at = NOW()`,
		key, value,
	)
	return err
}

func (r *Repository) UpsertSubscription(ctx context.Context, userID, endpoint, p256dh, authSecret, userAgent string) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO push_subscriptions (user_id, endpoint, p256dh, auth_secret, user_agent, last_used_at)
		VALUES ($1::uuid, $2, $3, $4, NULLIF($5, ''), NOW())
		ON CONFLICT (endpoint) DO UPDATE SET
			user_id = EXCLUDED.user_id,
			p256dh = EXCLUDED.p256dh,
			auth_secret = EXCLUDED.auth_secret,
			user_agent = EXCLUDED.user_agent,
			last_used_at = NOW()`,
		userID, endpoint, p256dh, authSecret, userAgent,
	)
	return err
}

func (r *Repository) ListSubscriptionsByUser(ctx context.Context, userID string) ([]PushSubscription, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, user_id::text, endpoint, p256dh, auth_secret, COALESCE(user_agent, ''), created_at, last_used_at
		FROM push_subscriptions
		WHERE user_id = $1::uuid
		ORDER BY created_at DESC`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	subs := make([]PushSubscription, 0)
	for rows.Next() {
		var sub PushSubscription
		if err := rows.Scan(
			&sub.ID, &sub.UserID, &sub.Endpoint, &sub.P256dh, &sub.AuthSecret,
			&sub.UserAgent, &sub.CreatedAt, &sub.LastUsedAt,
		); err != nil {
			return nil, err
		}
		subs = append(subs, sub)
	}
	return subs, rows.Err()
}

func (r *Repository) CountSubscriptionsByUser(ctx context.Context, userID string) (int, error) {
	var count int
	err := r.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM push_subscriptions WHERE user_id = $1::uuid`,
		userID,
	).Scan(&count)
	return count, err
}

func (r *Repository) DeleteSubscriptionByEndpoint(ctx context.Context, endpoint string) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM push_subscriptions WHERE endpoint = $1`, endpoint)
	return err
}

func (r *Repository) DeleteUserSubscription(ctx context.Context, userID, endpoint string) error {
	_, err := r.db.ExecContext(ctx, `
		DELETE FROM push_subscriptions
		WHERE user_id = $1::uuid AND endpoint = $2`,
		userID, endpoint,
	)
	return err
}

func (r *Repository) TouchSubscription(ctx context.Context, endpoint string) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE push_subscriptions SET last_used_at = NOW() WHERE endpoint = $1`,
		endpoint,
	)
	return err
}

func (r *Repository) HasNotificationSent(ctx context.Context, userID, notifType, scheduledDate string) (bool, error) {
	var exists bool
	err := r.db.QueryRowContext(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM notification_logs
			WHERE user_id = $1::uuid AND notification_type = $2 AND scheduled_date = $3::date
		)`,
		userID, notifType, scheduledDate,
	).Scan(&exists)
	return exists, err
}

func (r *Repository) LogNotificationSent(ctx context.Context, userID, notifType, scheduledDate string) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO notification_logs (user_id, notification_type, scheduled_date)
		VALUES ($1::uuid, $2, $3::date)
		ON CONFLICT (user_id, notification_type, scheduled_date) DO NOTHING`,
		userID, notifType, scheduledDate,
	)
	return err
}

func (r *Repository) ClaimNotificationSlot(ctx context.Context, userID, notifType, scheduledDate string) (bool, error) {
	res, err := r.db.ExecContext(ctx, `
		INSERT INTO notification_logs (user_id, notification_type, scheduled_date)
		VALUES ($1::uuid, $2, $3::date)
		ON CONFLICT (user_id, notification_type, scheduled_date) DO NOTHING`,
		userID, notifType, scheduledDate,
	)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

func (r *Repository) ReleaseNotificationSlot(ctx context.Context, userID, notifType, scheduledDate string) error {
	_, err := r.db.ExecContext(ctx, `
		DELETE FROM notification_logs
		WHERE user_id = $1::uuid AND notification_type = $2 AND scheduled_date = $3::date`,
		userID, notifType, scheduledDate,
	)
	return err
}
