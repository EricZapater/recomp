package body

import (
	"time"

	"recomp/backend/internal/settings"
)

// BodyTapeMeasurements holds optional tape circumferences (cm) and lean mass (kg),
// matching the fields supported by Hevy /v1/body_measurements.
type BodyTapeMeasurements struct {
	LeanMassKG     *float64 `json:"lean_mass_kg,omitempty"`
	NeckCM         *float64 `json:"neck_cm,omitempty"`
	ShoulderCM     *float64 `json:"shoulder_cm,omitempty"`
	ChestCM        *float64 `json:"chest_cm,omitempty"`
	LeftBicepCM    *float64 `json:"left_bicep_cm,omitempty"`
	RightBicepCM   *float64 `json:"right_bicep_cm,omitempty"`
	LeftForearmCM  *float64 `json:"left_forearm_cm,omitempty"`
	RightForearmCM *float64 `json:"right_forearm_cm,omitempty"`
	WaistCM        *float64 `json:"waist_cm,omitempty"`
	AbdomenCM      *float64 `json:"abdomen_cm,omitempty"`
	HipsCM         *float64 `json:"hips_cm,omitempty"`
	LeftThighCM    *float64 `json:"left_thigh_cm,omitempty"`
	RightThighCM   *float64 `json:"right_thigh_cm,omitempty"`
	LeftCalfCM     *float64 `json:"left_calf_cm,omitempty"`
	RightCalfCM    *float64 `json:"right_calf_cm,omitempty"`
}

// HasAny returns true if at least one measurement value is set.
func (m BodyTapeMeasurements) HasAny() bool {
	return m.LeanMassKG != nil ||
		m.NeckCM != nil ||
		m.ShoulderCM != nil ||
		m.ChestCM != nil ||
		m.LeftBicepCM != nil ||
		m.RightBicepCM != nil ||
		m.LeftForearmCM != nil ||
		m.RightForearmCM != nil ||
		m.WaistCM != nil ||
		m.AbdomenCM != nil ||
		m.HipsCM != nil ||
		m.LeftThighCM != nil ||
		m.RightThighCM != nil ||
		m.LeftCalfCM != nil ||
		m.RightCalfCM != nil
}

// MergeFrom overwrites fields in m with non-nil values from other.
func (m *BodyTapeMeasurements) MergeFrom(other BodyTapeMeasurements) {
	if other.LeanMassKG != nil {
		m.LeanMassKG = other.LeanMassKG
	}
	if other.NeckCM != nil {
		m.NeckCM = other.NeckCM
	}
	if other.ShoulderCM != nil {
		m.ShoulderCM = other.ShoulderCM
	}
	if other.ChestCM != nil {
		m.ChestCM = other.ChestCM
	}
	if other.LeftBicepCM != nil {
		m.LeftBicepCM = other.LeftBicepCM
	}
	if other.RightBicepCM != nil {
		m.RightBicepCM = other.RightBicepCM
	}
	if other.LeftForearmCM != nil {
		m.LeftForearmCM = other.LeftForearmCM
	}
	if other.RightForearmCM != nil {
		m.RightForearmCM = other.RightForearmCM
	}
	if other.WaistCM != nil {
		m.WaistCM = other.WaistCM
	}
	if other.AbdomenCM != nil {
		m.AbdomenCM = other.AbdomenCM
	}
	if other.HipsCM != nil {
		m.HipsCM = other.HipsCM
	}
	if other.LeftThighCM != nil {
		m.LeftThighCM = other.LeftThighCM
	}
	if other.RightThighCM != nil {
		m.RightThighCM = other.RightThighCM
	}
	if other.LeftCalfCM != nil {
		m.LeftCalfCM = other.LeftCalfCM
	}
	if other.RightCalfCM != nil {
		m.RightCalfCM = other.RightCalfCM
	}
}

// BodyMetric mirrors body_metrics with presigned photo URLs and tape measurements.
type BodyMetric struct {
	ID               int64                `json:"id"`
	UserID           string               `json:"user_id"`
	RecordedAt       string               `json:"recorded_at"`
	WeightKG         *float64             `json:"weight_kg"`
	WaistCM          *float64             `json:"waist_cm"`
	BodyFatEstPct    *float64             `json:"body_fat_est_pct"`
	BodyFatRange     *string              `json:"body_fat_range"`
	Measurements     BodyTapeMeasurements `json:"measurements"`
	FrontPhotoKey    *string              `json:"front_photo_key,omitempty"`
	SidePhotoKey     *string              `json:"side_photo_key,omitempty"`
	FrontPhotoURL    *string              `json:"front_photo_url,omitempty"`
	SidePhotoURL     *string              `json:"side_photo_url,omitempty"`
	AIVisualAnalysis *string              `json:"ai_visual_analysis"`
	Notes            *string              `json:"notes"`
	HevySyncedAt     *time.Time           `json:"hevy_synced_at"`
	HevySyncError    *string              `json:"hevy_sync_error,omitempty"`
	CreatedAt        time.Time            `json:"created_at"`
	UpdatedAt        time.Time            `json:"updated_at"`
}

// HevyImportResult summarizes importing body measurements from Hevy.
type HevyImportResult struct {
	Imported     int      `json:"imported"`
	UpdatedDates []string `json:"updated_dates"`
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
	HevyConfigured    bool                 `json:"hevy_configured"`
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
