package body

import "testing"

func ptrF(v float64) *float64 { return &v }
func ptrS(v string) *string   { return &v }

func TestComputeMovingAvg7D(t *testing.T) {
	metrics := []BodyMetric{
		{RecordedAt: "2026-12-01", WeightKG: ptrF(115.0)},
		{RecordedAt: "2026-12-03", WeightKG: ptrF(114.0)},
		{RecordedAt: "2026-12-05", WeightKG: ptrF(113.0)},
		{RecordedAt: "2026-12-10", WeightKG: ptrF(112.0)}, // window 2026-12-04..2026-12-10 includes 12-05 & 12-10
	}

	pts := ComputeMovingAvg7D(metrics)
	if len(pts) != 4 {
		t.Fatalf("expected 4 points, got %d", len(pts))
	}
	if *pts[0].MovingAvg7D != 115.0 {
		t.Fatalf("day 1 avg got %.2f, want 115.0", *pts[0].MovingAvg7D)
	}
	if *pts[2].MovingAvg7D != 114.0 {
		t.Fatalf("day 5 avg got %.2f, want 114.0", *pts[2].MovingAvg7D)
	}
	if *pts[3].MovingAvg7D != 112.5 {
		t.Fatalf("day 10 avg got %.2f, want 112.5", *pts[3].MovingAvg7D)
	}
}

func TestSelectComparisonCheckpoints(t *testing.T) {
	// 1. No prior photos -> day0
	d0, fw, mode := SelectComparisonCheckpoints(nil, "2026-12-16")
	if mode != "day0" || d0 != nil || fw != nil {
		t.Fatalf("expected day0 mode, got %s", mode)
	}

	// 2. Only Day 0 (<4 weeks ago) -> short
	shortList := []BodyMetric{
		{RecordedAt: "2026-12-01", FrontPhotoKey: ptrS("k1")},
		{RecordedAt: "2026-12-08", FrontPhotoKey: ptrS("k2")}, // too close to Day 0 (<10d) and current (<14d)
	}
	d0, fw, mode = SelectComparisonCheckpoints(shortList, "2026-12-16")
	if mode != "short" || d0 == nil || d0.RecordedAt != "2026-12-01" || fw != nil {
		t.Fatalf("expected short mode with day0=2026-12-01, got mode=%s d0=%v fw=%v", mode, d0, fw)
	}

	// 3. >= 4 weeks with intermediate checkpoint -> full
	fullList := []BodyMetric{
		{RecordedAt: "2026-10-01", FrontPhotoKey: ptrS("k_day0")},
		{RecordedAt: "2026-11-01", FrontPhotoKey: ptrS("k_nov1")},
		{RecordedAt: "2026-11-17", FrontPhotoKey: ptrS("k_nov17")}, // closest to 2026-12-16 - 28d = 2026-11-18
	}
	d0, fw, mode = SelectComparisonCheckpoints(fullList, "2026-12-16")
	if mode != "full" || d0 == nil || d0.RecordedAt != "2026-10-01" || fw == nil || fw.RecordedAt != "2026-11-17" {
		t.Fatalf("expected full mode with day0=2026-10-01 & fw=2026-11-17, got mode=%s d0=%v fw=%v", mode, d0, fw)
	}
}
