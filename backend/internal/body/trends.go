package body

import (
	"math"
	"time"
)

// ComputeMovingAvg7D computes a 7-day trailing moving average [date - 6d, date] on weight_kg.
func ComputeMovingAvg7D(ascMetrics []BodyMetric) []BodyTrendPoint {
	points := make([]BodyTrendPoint, 0, len(ascMetrics))
	dates := make([]time.Time, len(ascMetrics))
	for i, m := range ascMetrics {
		dt, _ := time.Parse("2006-01-02", m.RecordedAt)
		dates[i] = dt
	}

	for i, m := range ascMetrics {
		var avgPtr *float64
		if !dates[i].IsZero() {
			windowStart := dates[i].AddDate(0, 0, -6)
			var sum float64
			var count int
			for j := 0; j <= i; j++ {
				if ascMetrics[j].WeightKG != nil && !dates[j].IsZero() && !dates[j].Before(windowStart) {
					sum += *ascMetrics[j].WeightKG
					count++
				}
			}
			if count > 0 {
				avg := math.Round((sum/float64(count))*100) / 100
				avgPtr = &avg
			}
		}

		points = append(points, BodyTrendPoint{
			RecordedAt:    m.RecordedAt,
			WeightKG:      m.WeightKG,
			MovingAvg7D:   avgPtr,
			WaistCM:       m.WaistCM,
			BodyFatEstPct: m.BodyFatEstPct,
		})
	}
	return points
}

// SelectComparisonCheckpoints picks Day 0 and ~4-weeks-ago checkpoints strictly prior to currentDate.
// Modes: "day0" (1 block), "short" (2 blocks: Day 0 + current), "full" (3 blocks: Day 0 + ~4w + current).
func SelectComparisonCheckpoints(ascWithPhotos []BodyMetric, currentDate string) (day0 *BodyMetric, fourWeeks *BodyMetric, mode string) {
	currTime, err := time.Parse("2006-01-02", currentDate)
	if err != nil {
		return nil, nil, "day0"
	}

	var prior []BodyMetric
	for _, m := range ascWithPhotos {
		dt, parseErr := time.Parse("2006-01-02", m.RecordedAt)
		if parseErr != nil || !dt.Before(currTime) {
			continue
		}
		if (m.FrontPhotoKey != nil && *m.FrontPhotoKey != "") || (m.SidePhotoKey != nil && *m.SidePhotoKey != "") {
			prior = append(prior, m)
		}
	}

	if len(prior) == 0 {
		return nil, nil, "day0"
	}

	first := prior[0]
	day0 = &first
	day0Time, _ := time.Parse("2006-01-02", first.RecordedAt)
	targetTime := currTime.AddDate(0, 0, -28)

	var bestIdx = -1
	var bestDist time.Duration

	for i := 1; i < len(prior); i++ {
		candTime, _ := time.Parse("2006-01-02", prior[i].RecordedAt)
		// Must be >= 10 days after Day 0 and >= 14 days before currentDate
		if candTime.Sub(day0Time) < 10*24*time.Hour {
			continue
		}
		if currTime.Sub(candTime) < 14*24*time.Hour {
			continue
		}
		dist := candTime.Sub(targetTime)
		if dist < 0 {
			dist = -dist
		}
		if bestIdx == -1 || dist < bestDist {
			bestIdx = i
			bestDist = dist
		}
	}

	if bestIdx != -1 {
		mid := prior[bestIdx]
		fourWeeks = &mid
		return day0, fourWeeks, "full"
	}

	return day0, nil, "short"
}
