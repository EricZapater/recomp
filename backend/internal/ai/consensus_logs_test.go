package ai

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

type mockConsensusReader struct {
	logs map[string]map[int64]*ConsensusLog
}

func (m *mockConsensusReader) ListByUser(_ context.Context, userID, taskType string, _, _ int) ([]ConsensusLogListItem, int, error) {
	userLogs := m.logs[userID]
	items := make([]ConsensusLogListItem, 0)
	for _, entry := range userLogs {
		if taskType != "" && entry.TaskType != taskType {
			continue
		}
		items = append(items, entry.ConsensusLogListItem)
	}
	return items, len(items), nil
}

func (m *mockConsensusReader) GetByID(_ context.Context, userID string, id int64) (*ConsensusLog, error) {
	userLogs := m.logs[userID]
	if userLogs == nil {
		return nil, ErrConsensusLogNotFound
	}
	entry, ok := userLogs[id]
	if !ok {
		return nil, ErrConsensusLogNotFound
	}
	return entry, nil
}

func (m *mockConsensusReader) DeleteByID(_ context.Context, userID string, id int64) error {
	userLogs := m.logs[userID]
	if userLogs == nil {
		return ErrConsensusLogNotFound
	}
	if _, ok := userLogs[id]; !ok {
		return ErrConsensusLogNotFound
	}
	delete(userLogs, id)
	return nil
}

func TestIsValidConsensusTaskType(t *testing.T) {
	for _, valid := range []string{"meal", "body", "nutrition_plan"} {
		if !IsValidConsensusTaskType(valid) {
			t.Fatalf("expected %q to be valid", valid)
		}
	}
	for _, invalid := range []string{"", "workout", "coach", "MEAL"} {
		if IsValidConsensusTaskType(invalid) {
			t.Fatalf("expected %q to be invalid", invalid)
		}
	}
}

func TestNilConsensusLogStoreIsSafe(t *testing.T) {
	store := NewConsensusLogStore(nil)
	id, err := store.Record(context.Background(), ConsensusLogEntry{
		UserID:   "u1",
		TaskType: ConsensusTaskMeal,
	})
	if err != nil || id != 0 {
		t.Fatalf("expected (0, nil) from nil-db store, got (%d, %v)", id, err)
	}
}

func TestConsensusLogHandlerUserScopingAndValidation(t *testing.T) {
	gin.SetMode(gin.TestMode)

	reader := &mockConsensusReader{
		logs: map[string]map[int64]*ConsensusLog{
			"user-a": {
				1: {
					ConsensusLogListItem: ConsensusLogListItem{
						ID:            1,
						TaskType:      ConsensusTaskMeal,
						AIMode:        ModeDual,
						Providers:     []string{ProviderGemini, ProviderCloudflare},
						Iterations:    2,
						MaxIterations: 3,
						Agreed:        true,
						InputSummary:  "Pollastre amb arròs",
						ResultSummary: "564 kcal",
						CreatedAt:     time.Now(),
					},
					Rounds:      json.RawMessage(`[]`),
					FinalResult: json.RawMessage(`{"totals":{"kcal":564}}`),
				},
			},
			"user-b": {
				2: {
					ConsensusLogListItem: ConsensusLogListItem{
						ID:       2,
						TaskType: ConsensusTaskBody,
					},
				},
			},
		},
	}

	handler := NewConsensusLogHandler(reader)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("user_id", c.GetHeader("X-Test-User"))
		c.Next()
	})
	r.GET("/api/ai/consensus-logs", handler.ListLogs)
	r.GET("/api/ai/consensus-logs/:id", handler.GetLog)
	r.DELETE("/api/ai/consensus-logs/:id", handler.DeleteLog)

	// Invalid task_type returns 400
	req := httptest.NewRequest(http.MethodGet, "/api/ai/consensus-logs?task_type=invalid", nil)
	req.Header.Set("X-Test-User", "user-a")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid task_type, got %d", w.Code)
	}

	// List user-a logs returns only log 1
	req = httptest.NewRequest(http.MethodGet, "/api/ai/consensus-logs?task_type=meal", nil)
	req.Header.Set("X-Test-User", "user-a")
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 listing logs, got %d", w.Code)
	}
	var listResp struct {
		Logs  []ConsensusLogListItem `json:"logs"`
		Total int                    `json:"total"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("invalid list JSON: %v", err)
	}
	if listResp.Total != 1 || len(listResp.Logs) != 1 || listResp.Logs[0].ID != 1 {
		t.Fatalf("unexpected list response: %+v", listResp)
	}

	// Cross-user GetLog returns 404
	req = httptest.NewRequest(http.MethodGet, "/api/ai/consensus-logs/2", nil)
	req.Header.Set("X-Test-User", "user-a")
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for another user's log, got %d", w.Code)
	}

	// Owner GetLog returns 200
	req = httptest.NewRequest(http.MethodGet, "/api/ai/consensus-logs/1", nil)
	req.Header.Set("X-Test-User", "user-a")
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 for owner log, got %d", w.Code)
	}

	// Cross-user DeleteLog returns 404
	req = httptest.NewRequest(http.MethodDelete, "/api/ai/consensus-logs/2", nil)
	req.Header.Set("X-Test-User", "user-a")
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404 deleting another user's log, got %d", w.Code)
	}

	// Owner DeleteLog returns 200 and removes it
	req = httptest.NewRequest(http.MethodDelete, "/api/ai/consensus-logs/1", nil)
	req.Header.Set("X-Test-User", "user-a")
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 deleting owner log, got %d", w.Code)
	}
	if _, err := reader.GetByID(context.Background(), "user-a", 1); err != ErrConsensusLogNotFound {
		t.Fatalf("expected log 1 to be deleted, got err=%v", err)
	}
}
