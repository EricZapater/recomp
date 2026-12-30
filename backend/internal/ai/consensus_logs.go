package ai

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

const (
	ConsensusTaskMeal          = "meal"
	ConsensusTaskBody          = "body"
	ConsensusTaskNutritionPlan = "nutrition_plan"
	ConsensusTaskCoach         = "coach"
)

var ErrConsensusLogNotFound = errors.New("registre de consens no trobat")

// IsValidConsensusTaskType validates a consensus log task_type filter.
func IsValidConsensusTaskType(taskType string) bool {
	switch strings.TrimSpace(taskType) {
	case ConsensusTaskMeal, ConsensusTaskBody, ConsensusTaskNutritionPlan, ConsensusTaskCoach:
		return true
	default:
		return false
	}
}

// ConsensusLogEntry holds the payload to persist a completed AI consensus run.
type ConsensusLogEntry struct {
	UserID        string
	TaskType      string
	AIMode        string
	Providers     []string
	Iterations    int
	MaxIterations int
	Agreed        bool
	InputSummary  string
	ResultSummary string
	Rounds        any
	FinalResult   any
	Metadata      any
	DurationMS    int
}

// ConsensusLogListItem represents a lightweight row returned by the list endpoint.
type ConsensusLogListItem struct {
	ID            int64           `json:"id"`
	TaskType      string          `json:"task_type"`
	AIMode        string          `json:"ai_mode"`
	Providers     []string        `json:"providers"`
	Iterations    int             `json:"iterations"`
	MaxIterations int             `json:"max_iterations"`
	Agreed        bool            `json:"agreed"`
	InputSummary  string          `json:"input_summary"`
	ResultSummary string          `json:"result_summary"`
	Metadata      json.RawMessage `json:"metadata"`
	DurationMS    int             `json:"duration_ms"`
	CreatedAt     time.Time       `json:"created_at"`
}

// ConsensusLog includes full round-by-round transcript and final result JSON.
type ConsensusLog struct {
	ConsensusLogListItem
	Rounds      json.RawMessage `json:"rounds"`
	FinalResult json.RawMessage `json:"final_result"`
}

// ConsensusLogRecorder persists consensus log entries (best-effort from domain services).
type ConsensusLogRecorder interface {
	Record(ctx context.Context, entry ConsensusLogEntry) (int64, error)
}

// ConsensusLogReader exposes per-user consensus log queries and deletion.
type ConsensusLogReader interface {
	ListByUser(ctx context.Context, userID, taskType string, limit, offset int) ([]ConsensusLogListItem, int, error)
	GetByID(ctx context.Context, userID string, id int64) (*ConsensusLog, error)
	DeleteByID(ctx context.Context, userID string, id int64) error
}

// ConsensusLogStore stores and retrieves AI consensus logs from PostgreSQL.
type ConsensusLogStore struct {
	db *sql.DB
}

// NewConsensusLogStore creates a PostgreSQL-backed ConsensusLogStore.
func NewConsensusLogStore(db *sql.DB) *ConsensusLogStore {
	return &ConsensusLogStore{db: db}
}

func marshalJSONOrDefault(v any, fallback string) []byte {
	if v == nil {
		return []byte(fallback)
	}
	if raw, ok := v.(json.RawMessage); ok {
		if len(raw) == 0 || !json.Valid(raw) {
			return []byte(fallback)
		}
		return raw
	}
	b, err := json.Marshal(v)
	if err != nil || len(b) == 0 || string(b) == "null" {
		return []byte(fallback)
	}
	return b
}

// Record inserts a consensus log entry scoped to entry.UserID.
func (s *ConsensusLogStore) Record(ctx context.Context, entry ConsensusLogEntry) (int64, error) {
	if s == nil || s.db == nil {
		return 0, nil
	}
	providers := entry.Providers
	if providers == nil {
		providers = []string{}
	}
	providersJSON := marshalJSONOrDefault(providers, "[]")
	roundsJSON := marshalJSONOrDefault(entry.Rounds, "[]")
	finalJSON := marshalJSONOrDefault(entry.FinalResult, "{}")
	metaJSON := marshalJSONOrDefault(entry.Metadata, "{}")

	maxIter := entry.MaxIterations
	if maxIter <= 0 {
		maxIter = 3
	}
	iters := entry.Iterations
	if iters <= 0 {
		iters = 1
	}
	dur := entry.DurationMS
	if dur < 0 {
		dur = 0
	}

	var id int64
	err := s.db.QueryRowContext(ctx, `
		INSERT INTO ai_consensus_logs (
			user_id, task_type, ai_mode, providers, iterations, max_iterations,
			agreed, input_summary, result_summary, rounds, final_result, metadata, duration_ms
		)
		VALUES ($1::uuid, $2, $3, $4::jsonb, $5, $6, $7, $8, $9, $10::jsonb, $11::jsonb, $12::jsonb, $13)
		RETURNING id`,
		entry.UserID,
		strings.TrimSpace(entry.TaskType),
		NormalizeMode(entry.AIMode),
		providersJSON,
		iters,
		maxIter,
		entry.Agreed,
		strings.TrimSpace(entry.InputSummary),
		strings.TrimSpace(entry.ResultSummary),
		roundsJSON,
		finalJSON,
		metaJSON,
		dur,
	).Scan(&id)
	if err != nil {
		return 0, err
	}
	return id, nil
}

// ListByUser returns paginated consensus logs strictly scoped to userID.
func (s *ConsensusLogStore) ListByUser(ctx context.Context, userID, taskType string, limit, offset int) ([]ConsensusLogListItem, int, error) {
	if limit <= 0 {
		limit = 30
	} else if limit > 100 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}

	cleanTask := strings.TrimSpace(taskType)

	countQuery := `SELECT COUNT(*)::int FROM ai_consensus_logs WHERE user_id = $1::uuid`
	listQuery := `
		SELECT id, task_type, ai_mode, providers, iterations, max_iterations,
		       agreed, input_summary, result_summary, metadata, duration_ms, created_at
		FROM ai_consensus_logs
		WHERE user_id = $1::uuid`
	args := []any{userID}
	if cleanTask != "" {
		countQuery += ` AND task_type = $2`
		listQuery += ` AND task_type = $2`
		args = append(args, cleanTask)
	}

	var total int
	if err := s.db.QueryRowContext(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	if cleanTask != "" {
		listQuery += ` ORDER BY created_at DESC, id DESC LIMIT $3 OFFSET $4`
	} else {
		listQuery += ` ORDER BY created_at DESC, id DESC LIMIT $2 OFFSET $3`
	}
	listArgs := append(append([]any{}, args...), limit, offset)

	rows, err := s.db.QueryContext(ctx, listQuery, listArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	items := make([]ConsensusLogListItem, 0)
	for rows.Next() {
		var item ConsensusLogListItem
		var provRaw, metaRaw []byte
		if err := rows.Scan(
			&item.ID, &item.TaskType, &item.AIMode, &provRaw,
			&item.Iterations, &item.MaxIterations, &item.Agreed,
			&item.InputSummary, &item.ResultSummary, &metaRaw,
			&item.DurationMS, &item.CreatedAt,
		); err != nil {
			return nil, 0, err
		}
		item.Providers = decodeStringSlice(provRaw)
		if len(metaRaw) > 0 {
			item.Metadata = json.RawMessage(metaRaw)
		} else {
			item.Metadata = json.RawMessage(`{}`)
		}
		items = append(items, item)
	}
	return items, total, rows.Err()
}

// GetByID fetches one full consensus log strictly scoped to userID.
func (s *ConsensusLogStore) GetByID(ctx context.Context, userID string, id int64) (*ConsensusLog, error) {
	var logEntry ConsensusLog
	var provRaw, metaRaw, roundsRaw, finalRaw []byte
	err := s.db.QueryRowContext(ctx, `
		SELECT id, task_type, ai_mode, providers, iterations, max_iterations,
		       agreed, input_summary, result_summary, metadata, duration_ms, created_at,
		       rounds, final_result
		FROM ai_consensus_logs
		WHERE user_id = $1::uuid AND id = $2`,
		userID, id,
	).Scan(
		&logEntry.ID, &logEntry.TaskType, &logEntry.AIMode, &provRaw,
		&logEntry.Iterations, &logEntry.MaxIterations, &logEntry.Agreed,
		&logEntry.InputSummary, &logEntry.ResultSummary, &metaRaw,
		&logEntry.DurationMS, &logEntry.CreatedAt,
		&roundsRaw, &finalRaw,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrConsensusLogNotFound
	}
	if err != nil {
		return nil, err
	}
	logEntry.Providers = decodeStringSlice(provRaw)
	if len(metaRaw) > 0 {
		logEntry.Metadata = json.RawMessage(metaRaw)
	} else {
		logEntry.Metadata = json.RawMessage(`{}`)
	}
	if len(roundsRaw) > 0 {
		logEntry.Rounds = json.RawMessage(roundsRaw)
	} else {
		logEntry.Rounds = json.RawMessage(`[]`)
	}
	if len(finalRaw) > 0 {
		logEntry.FinalResult = json.RawMessage(finalRaw)
	} else {
		logEntry.FinalResult = json.RawMessage(`{}`)
	}
	return &logEntry, nil
}

// DeleteByID removes a consensus log strictly scoped to userID.
func (s *ConsensusLogStore) DeleteByID(ctx context.Context, userID string, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM ai_consensus_logs WHERE user_id = $1::uuid AND id = $2`, userID, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrConsensusLogNotFound
	}
	return nil
}

func decodeStringSlice(raw []byte) []string {
	var out []string
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &out)
	}
	if out == nil {
		return []string{}
	}
	return out
}
