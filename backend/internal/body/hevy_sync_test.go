package body

import (
	"testing"
)

func fp(v float64) *float64 { return &v }

func TestValidateTapeMeasurements(t *testing.T) {
	valid := BodyTapeMeasurements{
		LeanMassKG:     fp(68.5),
		NeckCM:         fp(39.0),
		ShoulderCM:     fp(122.0),
		ChestCM:        fp(104.5),
		LeftBicepCM:    fp(37.0),
		RightBicepCM:   fp(37.5),
		LeftForearmCM:  fp(29.0),
		RightForearmCM: fp(29.5),
		WaistCM:        fp(86.0),
		AbdomenCM:      fp(89.0),
		HipsCM:         fp(98.0),
		LeftThighCM:    fp(59.0),
		RightThighCM:   fp(59.5),
		LeftCalfCM:     fp(38.0),
		RightCalfCM:    fp(38.5),
	}
	if err := validateTapeMeasurements(valid); err != nil {
		t.Fatalf("expected valid tape measurements, got error: %v", err)
	}

	invalidCases := []struct {
		name string
		m    BodyTapeMeasurements
	}{
		{"neck too low", BodyTapeMeasurements{NeckCM: fp(10)}},
		{"shoulder too high", BodyTapeMeasurements{ShoulderCM: fp(300)}},
		{"bicep too low", BodyTapeMeasurements{LeftBicepCM: fp(5)}},
		{"waist too high", BodyTapeMeasurements{WaistCM: fp(300)}},
		{"calf too low", BodyTapeMeasurements{RightCalfCM: fp(5)}},
		{"lean mass too high", BodyTapeMeasurements{LeanMassKG: fp(350)}},
	}
	for _, tc := range invalidCases {
		if err := validateTapeMeasurements(tc.m); err == nil {
			t.Errorf("%s: expected validation error, got nil", tc.name)
		}
	}
}

func TestBodyTapeMeasurements_HasAnyAndMerge(t *testing.T) {
	var empty BodyTapeMeasurements
	if empty.HasAny() {
		t.Fatal("expected empty measurements HasAny()=false")
	}

	base := BodyTapeMeasurements{
		NeckCM:  fp(39.0),
		ChestCM: fp(104.0),
	}
	if !base.HasAny() {
		t.Fatal("expected non-empty measurements HasAny()=true")
	}

	patch := BodyTapeMeasurements{
		ChestCM: fp(105.0),
		WaistCM: fp(85.0),
	}
	base.MergeFrom(patch)
	if base.NeckCM == nil || *base.NeckCM != 39.0 {
		t.Errorf("expected neck preserved as 39.0, got %v", base.NeckCM)
	}
	if base.ChestCM == nil || *base.ChestCM != 105.0 {
		t.Errorf("expected chest updated to 105.0, got %v", base.ChestCM)
	}
	if base.WaistCM == nil || *base.WaistCM != 85.0 {
		t.Errorf("expected waist set to 85.0, got %v", base.WaistCM)
	}
}

func TestMetricToHevyData_MirrorsWaist(t *testing.T) {
	m := &BodyMetric{
		RecordedAt:    "2026-06-15",
		WeightKG:      fp(84.2),
		WaistCM:       fp(88.5),
		BodyFatEstPct: fp(19.0),
		Measurements: BodyTapeMeasurements{
			NeckCM: fp(39.5),
		},
	}
	d := metricToHevyData(m)
	if d.Date != "2026-06-15" || d.WeightKG == nil || *d.WeightKG != 84.2 {
		t.Fatalf("unexpected header fields: %+v", d)
	}
	if d.FatPercent == nil || *d.FatPercent != 19.0 {
		t.Fatalf("expected FatPercent 19.0, got %v", d.FatPercent)
	}
	if d.Measurements.WaistCM == nil || *d.Measurements.WaistCM != 88.5 {
		t.Fatalf("expected mirrored WaistCM 88.5, got %v", d.Measurements.WaistCM)
	}
	if d.Measurements.NeckCM == nil || *d.Measurements.NeckCM != 39.5 {
		t.Fatalf("expected NeckCM 39.5, got %v", d.Measurements.NeckCM)
	}
}
