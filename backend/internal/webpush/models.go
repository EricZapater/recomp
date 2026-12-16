package webpush

import "time"

// PushSubscription mirrors a browser Web Push subscription row in push_subscriptions.
type PushSubscription struct {
	ID         int64      `json:"id"`
	UserID     string     `json:"user_id"`
	Endpoint   string     `json:"endpoint"`
	P256dh     string     `json:"p256dh"`
	AuthSecret string     `json:"auth_secret"`
	UserAgent  string     `json:"user_agent"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
}

// PushPayload represents the JSON payload delivered to the PWA Service Worker.
type PushPayload struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	URL   string `json:"url"`
	Tag   string `json:"tag,omitempty"`
}
