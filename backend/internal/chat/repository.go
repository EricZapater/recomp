package chat

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
)

var ErrSessionNotFound = errors.New("sessió de xat no trobada")

// Repository manages PostgreSQL persistence for chat_sessions and chat_messages.
type Repository struct {
	db *sql.DB
}

// NewRepository creates a chat Repository.
func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) ListSessions(ctx context.Context, userID string, limit int) ([]ChatSession, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id::text, user_id::text, title, created_at, updated_at
		FROM chat_sessions
		WHERE user_id = $1
		ORDER BY updated_at DESC
		LIMIT $2`,
		userID, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	sessions := make([]ChatSession, 0)
	for rows.Next() {
		var s ChatSession
		if err := rows.Scan(&s.ID, &s.UserID, &s.Title, &s.CreatedAt, &s.UpdatedAt); err != nil {
			return nil, err
		}
		sessions = append(sessions, s)
	}
	return sessions, rows.Err()
}

func (r *Repository) CreateSession(ctx context.Context, userID, title string) (*ChatSession, error) {
	clean := strings.TrimSpace(title)
	if clean == "" {
		clean = "Nova conversa"
	}
	var s ChatSession
	err := r.db.QueryRowContext(ctx, `
		INSERT INTO chat_sessions (user_id, title)
		VALUES ($1, $2)
		RETURNING id::text, user_id::text, title, created_at, updated_at`,
		userID, clean,
	).Scan(&s.ID, &s.UserID, &s.Title, &s.CreatedAt, &s.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &s, nil
}

func (r *Repository) GetSession(ctx context.Context, userID, sessionID string) (*ChatSession, error) {
	var s ChatSession
	err := r.db.QueryRowContext(ctx, `
		SELECT id::text, user_id::text, title, created_at, updated_at
		FROM chat_sessions
		WHERE user_id = $1 AND id = $2::uuid`,
		userID, sessionID,
	).Scan(&s.ID, &s.UserID, &s.Title, &s.CreatedAt, &s.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrSessionNotFound
	}
	if err != nil {
		return nil, err
	}
	return &s, nil
}

func (r *Repository) UpdateSessionTitle(ctx context.Context, userID, sessionID, title string) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE chat_sessions SET title = $3, updated_at = NOW()
		WHERE user_id = $1 AND id = $2::uuid`,
		userID, sessionID, title,
	)
	return err
}

func (r *Repository) TouchSession(ctx context.Context, userID, sessionID string) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE chat_sessions SET updated_at = NOW()
		WHERE user_id = $1 AND id = $2::uuid`,
		userID, sessionID,
	)
	return err
}

func (r *Repository) DeleteSession(ctx context.Context, userID, sessionID string) error {
	res, err := r.db.ExecContext(ctx, `
		DELETE FROM chat_sessions
		WHERE user_id = $1 AND id = $2::uuid`,
		userID, sessionID,
	)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrSessionNotFound
	}
	return nil
}

func (r *Repository) ListMessages(ctx context.Context, userID, sessionID string, limit int) ([]ChatMessage, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, session_id::text, user_id::text, role, COALESCE(provider, ''), content, tool_calls, created_at
		FROM (
			SELECT id, session_id, user_id, role, provider, content, tool_calls, created_at
			FROM chat_messages
			WHERE user_id = $1 AND session_id = $2::uuid
			ORDER BY created_at DESC, id DESC
			LIMIT $3
		) sub
		ORDER BY created_at ASC, id ASC`,
		userID, sessionID, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	msgs := make([]ChatMessage, 0)
	for rows.Next() {
		var m ChatMessage
		var tcRaw []byte
		if err := rows.Scan(&m.ID, &m.SessionID, &m.UserID, &m.Role, &m.Provider, &m.Content, &tcRaw, &m.CreatedAt); err != nil {
			return nil, err
		}
		if len(tcRaw) > 0 {
			_ = json.Unmarshal(tcRaw, &m.ToolCalls)
		}
		msgs = append(msgs, m)
	}
	return msgs, rows.Err()
}

func (r *Repository) InsertMessage(ctx context.Context, sessionID, userID, role, provider, content string, toolCalls []ToolCallSummary) (*ChatMessage, error) {
	var tcArg any
	if len(toolCalls) > 0 {
		raw, err := json.Marshal(toolCalls)
		if err != nil {
			return nil, err
		}
		tcArg = raw
	}

	var m ChatMessage
	var tcOut []byte
	err := r.db.QueryRowContext(ctx, `
		INSERT INTO chat_messages (session_id, user_id, role, provider, content, tool_calls)
		VALUES ($1::uuid, $2::uuid, $3, NULLIF($4, ''), $5, $6)
		RETURNING id, session_id::text, user_id::text, role, COALESCE(provider, ''), content, tool_calls, created_at`,
		sessionID, userID, role, strings.TrimSpace(provider), content, tcArg,
	).Scan(&m.ID, &m.SessionID, &m.UserID, &m.Role, &m.Provider, &m.Content, &tcOut, &m.CreatedAt)
	if err != nil {
		return nil, err
	}
	if len(tcOut) > 0 {
		_ = json.Unmarshal(tcOut, &m.ToolCalls)
	}
	return &m, nil
}
