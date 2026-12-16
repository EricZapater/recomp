package chat

import (
	"encoding/json"
	"time"
)

// ChatSession mirrors a row in chat_sessions.
type ChatSession struct {
	ID        string    `json:"id"`
	UserID    string    `json:"user_id"`
	Title     string    `json:"title"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// ToolCallSummary records one tool execution metadata attached to an assistant message.
type ToolCallSummary struct {
	Name  string          `json:"name"`
	Label string          `json:"label"`
	Args  json.RawMessage `json:"args,omitempty"`
	OK    bool            `json:"ok"`
}

// ChatMessage mirrors a row in chat_messages.
type ChatMessage struct {
	ID        int64             `json:"id"`
	SessionID string            `json:"session_id"`
	UserID    string            `json:"user_id"`
	Role      string            `json:"role"`
	Provider  string            `json:"provider,omitempty"`
	Content   string            `json:"content"`
	ToolCalls []ToolCallSummary `json:"tool_calls,omitempty"`
	CreatedAt time.Time         `json:"created_at"`
}
