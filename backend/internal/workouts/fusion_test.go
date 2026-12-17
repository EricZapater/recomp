package workouts

import (
	"testing"
	"time"
)

func TestShouldFuseWorkouts(t *testing.T) {
	base := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)

	// Same time strength_training -> fuse
	if !ShouldFuseWorkouts(base, base.Add(45*time.Minute), base, base.Add(45*time.Minute), "strength_training") {
		t.Fatalf("expected identical strength session to fuse")
	}

	// Within +-25 min for strength_training -> fuse
	if !ShouldFuseWorkouts(base, base.Add(40*time.Minute), base.Add(25*time.Minute), base.Add(65*time.Minute), "strength_training") {
		t.Fatalf("expected +25m strength session to fuse")
	}

	// Separate walk beforehand (no overlap) -> do NOT fuse
	walkStart := base.Add(-90 * time.Minute)
	walkEnd := base.Add(-45 * time.Minute)
	if ShouldFuseWorkouts(base, base.Add(45*time.Minute), walkStart, walkEnd, "walking") {
		t.Fatalf("expected separate walk not to fuse")
	}

	// Overlapping non-strength activity >= 15m -> fuse
	if !ShouldFuseWorkouts(base, base.Add(45*time.Minute), base.Add(10*time.Minute), base.Add(40*time.Minute), "cycling") {
		t.Fatalf("expected 30m overlap to fuse")
	}

	// Overlapping non-strength < 15m -> do NOT fuse
	if ShouldFuseWorkouts(base, base.Add(45*time.Minute), base.Add(35*time.Minute), base.Add(65*time.Minute), "walking") {
		t.Fatalf("expected 10m overlap walk not to fuse")
	}

	// COROS & Health Connect strength activity names -> fuse
	if !ShouldFuseWorkouts(base, base.Add(45*time.Minute), base.Add(5*time.Minute), base.Add(50*time.Minute), "Weightlifting") {
		t.Fatalf("expected COROS/HC Weightlifting session to fuse")
	}
	if !ShouldFuseWorkouts(base, base.Add(45*time.Minute), base.Add(-10*time.Minute), base.Add(35*time.Minute), "Functional Strength") {
		t.Fatalf("expected Functional Strength session to fuse")
	}
}

func TestComputeHevyVolume(t *testing.T) {
	w80 := 80.0
	w225 := 22.5
	wZero := 0.0
	r8 := 8
	r10 := 10
	r12 := 12

	exs := []HevyExercise{
		{
			Title: "Press banca",
			Sets: []HevySet{
				{WeightKG: &w80, Reps: &r8},
				{WeightKG: &w80, Reps: &r8},
			},
		},
		{
			Title: "Rem manuella",
			Sets: []HevySet{
				{WeightKG: &w225, Reps: &r10},
				{WeightKG: &wZero, Reps: &r12},
			},
		},
	}

	got := ComputeHevyVolume(exs)
	want := 80.0*8*2 + 22.5*10 // 1280 + 225 = 1505
	if got != want {
		t.Fatalf("got volume %.2f, want %.2f", got, want)
	}
}
