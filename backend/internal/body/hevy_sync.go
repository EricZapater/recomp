package body

import (
	"context"
)

// HevyMeasurementData is the transport-agnostic body measurement structure
// exchanged between body.Service and the Hevy integration adapter.
type HevyMeasurementData struct {
	Date         string
	WeightKG     *float64
	FatPercent   *float64
	Measurements BodyTapeMeasurements
}

// HevyMeasurementsSyncer abstracts Hevy /v1/body_measurements integration
// to keep internal/body decoupled from internal/workouts.
type HevyMeasurementsSyncer interface {
	IsHevyConfigured(ctx context.Context, userID string) bool
	PushBodyMeasurement(ctx context.Context, userID, dateStr string, data HevyMeasurementData) error
	PullBodyMeasurements(ctx context.Context, userID string) ([]HevyMeasurementData, error)
}

// ConfigureHevySync attaches the optional Hevy body measurements sync adapter.
func (s *Service) ConfigureHevySync(syncer HevyMeasurementsSyncer) {
	s.hevySync = syncer
}

func metricToHevyData(m *BodyMetric) HevyMeasurementData {
	meas := m.Measurements
	if meas.WaistCM == nil && m.WaistCM != nil {
		v := *m.WaistCM
		meas.WaistCM = &v
	}
	return HevyMeasurementData{
		Date:         m.RecordedAt,
		WeightKG:     m.WeightKG,
		FatPercent:   m.BodyFatEstPct,
		Measurements: meas,
	}
}
