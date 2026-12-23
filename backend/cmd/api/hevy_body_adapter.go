package main

import (
	"context"

	"recomp/backend/internal/body"
	"recomp/backend/internal/workouts"
)

type hevyBodySyncAdapter struct {
	workouts *workouts.Service
}

func (a *hevyBodySyncAdapter) IsHevyConfigured(ctx context.Context, userID string) bool {
	return a.workouts.IsHevyConfigured(ctx, userID)
}

func (a *hevyBodySyncAdapter) PushBodyMeasurement(ctx context.Context, userID, dateStr string, data body.HevyMeasurementData) error {
	patch := workouts.HevyPutBodyMeasurement{
		WeightKG:       data.WeightKG,
		LeanMassKG:     data.Measurements.LeanMassKG,
		FatPercent:     data.FatPercent,
		NeckCM:         data.Measurements.NeckCM,
		ShoulderCM:     data.Measurements.ShoulderCM,
		ChestCM:        data.Measurements.ChestCM,
		LeftBicepCM:    data.Measurements.LeftBicepCM,
		RightBicepCM:   data.Measurements.RightBicepCM,
		LeftForearmCM:  data.Measurements.LeftForearmCM,
		RightForearmCM: data.Measurements.RightForearmCM,
		Abdomen:        data.Measurements.AbdomenCM,
		Waist:          data.Measurements.WaistCM,
		Hips:           data.Measurements.HipsCM,
		LeftThigh:      data.Measurements.LeftThighCM,
		RightThigh:     data.Measurements.RightThighCM,
		LeftCalf:       data.Measurements.LeftCalfCM,
		RightCalf:      data.Measurements.RightCalfCM,
	}
	return a.workouts.PushBodyMeasurement(ctx, userID, dateStr, patch)
}

func (a *hevyBodySyncAdapter) PullBodyMeasurements(ctx context.Context, userID string) ([]body.HevyMeasurementData, error) {
	items, err := a.workouts.PullBodyMeasurements(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]body.HevyMeasurementData, 0, len(items))
	for _, it := range items {
		out = append(out, body.HevyMeasurementData{
			Date:       it.Date,
			WeightKG:   it.WeightKG,
			FatPercent: it.FatPercent,
			Measurements: body.BodyTapeMeasurements{
				LeanMassKG:     it.LeanMassKG,
				NeckCM:         it.NeckCM,
				ShoulderCM:     it.ShoulderCM,
				ChestCM:        it.ChestCM,
				LeftBicepCM:    it.LeftBicepCM,
				RightBicepCM:   it.RightBicepCM,
				LeftForearmCM:  it.LeftForearmCM,
				RightForearmCM: it.RightForearmCM,
				WaistCM:        it.Waist,
				AbdomenCM:      it.Abdomen,
				HipsCM:         it.Hips,
				LeftThighCM:    it.LeftThigh,
				RightThighCM:   it.RightThigh,
				LeftCalfCM:     it.LeftCalf,
				RightCalfCM:    it.RightCalf,
			},
		})
	}
	return out, nil
}
