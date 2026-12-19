package body

import (
	"time"

	"recomp/backend/internal/settings"
)

// BodyMetric mirrors body_metrics with presigned photo URLs.
type BodyMetric struct {
	ID               int64     `json:"id"`
	UserID           string    `json:"user_id"`
	RecordedAt       string    `json:"recorded_at"`
	WeightKG         *float64  `json:"weight_kg"`
	WaistCM          *float64  `json:"waist_cm"`
	BodyFatEstPct    *float64  `json:"body_fat_est_pct"`
	BodyFatRange     *string   `json:"body_fat_range"`
	FrontPhotoKey    *string   `json:"front_photo_key,omitempty"`
	SidePhotoKey     *string   `json:"side_photo_key,omitempty"`
	FrontPhotoURL    *string   `json:"front_photo_url,omitempty"`
	SidePhotoURL     *string   `json:"side_photo_url,omitempty"`
	AIVisualAnalysis *string   `json:"ai_visual_analysis"`
	Notes            *string   `json:"notes"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

// BodyTrendPoint holds chart series points including the 7-day moving average weight.
type BodyTrendPoint struct {
	RecordedAt    string   `json:"recorded_at"`
	WeightKG      *float64 `json:"weight_kg"`
	MovingAvg7D   *float64 `json:"moving_avg_7d"`
	WaistCM       *float64 `json:"waist_cm"`
	BodyFatEstPct *float64 `json:"body_fat_est_pct"`
}

// BodyProgressAIResult mirrors schemas/body_progress_schema.json.
type BodyProgressAIResult struct {
	EstimatedBodyFatPct float64 `json:"estimated_body_fat_pct"`
	BodyFatRange        string  `json:"body_fat_range"`
	ReportMarkdown      string  `json:"report_markdown"`
}

// BodyMetricsListResponse is returned by GET /api/body-metrics.
type BodyMetricsListResponse struct {
	Metrics           []BodyMetric         `json:"metrics"`
	Trends            []BodyTrendPoint     `json:"trends"`
	Milestones        []settings.Milestone `json:"milestones"`
	InitialWeightKG   *float64             `json:"initial_weight_kg"`
	InitialBodyFatPct *float64             `json:"initial_body_fat_pct"`
}

// BodyProviderAnalysis holds one provider's result (or error) from a visual body progress review.
type BodyProviderAnalysis struct {
	Provider string                `json:"provider"`
	Label    string                `json:"label"`
	Model    string                `json:"model,omitempty"`
	Analysis *BodyProgressAIResult `json:"analysis,omitempty"`
	Error    string                `json:"error,omitempty"`
}

// BodyConsensusProposal mirrors schemas/body_progress_consensus_schema.json.
type BodyConsensusProposal struct {
	EstimatedBodyFatPct float64 `json:"estimated_body_fat_pct"`
	BodyFatRange        string  `json:"body_fat_range"`
	ReportMarkdown      string  `json:"report_markdown"`
	Agreed              bool    `json:"agreed"`
	ConsensusComment    string  `json:"consensus_comment"`
}

// BodyProviderProposal captures one AI provider's output within a body consensus round.
type BodyProviderProposal struct {
	Provider            string  `json:"provider"`
	Label               string  `json:"label"`
	Model               string  `json:"model,omitempty"`
	EstimatedBodyFatPct float64 `json:"estimated_body_fat_pct,omitempty"`
	BodyFatRange        string  `json:"body_fat_range,omitempty"`
	ReportMarkdown      string  `json:"report_markdown,omitempty"`
	Agreed              bool    `json:"agreed"`
	ConsensusComment    string  `json:"consensus_comment,omitempty"`
	Error               string  `json:"error,omitempty"`
}

// BodyConsensusRound captures all provider proposals for one iteration.
type BodyConsensusRound struct {
	Iteration int                    `json:"iteration"`
	Proposals []BodyProviderProposal `json:"proposals"`
	Agreed    bool                   `json:"agreed"`
	Summary   string                 `json:"summary,omitempty"`
}

// BodyConsensusSummary summarizes the multi-AI negotiation process for body composition.
type BodyConsensusSummary struct {
	Iterations    int                  `json:"iterations"`
	MaxIterations int                  `json:"max_iterations"`
	Agreed        bool                 `json:"agreed"`
	Providers     []string             `json:"providers"`
	Rounds        []BodyConsensusRound `json:"rounds"`
}

// BodyAnalyzeResponse is returned by POST /api/body-metrics/analyze.
type BodyAnalyzeResponse struct {
	Mode           string                 `json:"mode"`
	AIMode         string                 `json:"ai_mode"`
	Provider       string                 `json:"provider"`
	Metric         *BodyMetric            `json:"metric"`
	Analysis       BodyProgressAIResult   `json:"analysis"`
	Results        []BodyProviderAnalysis `json:"results,omitempty"`
	Consensus      *BodyConsensusSummary  `json:"consensus,omitempty"`
	ConsensusLogID *int64                 `json:"consensus_log_id,omitempty"`
}
