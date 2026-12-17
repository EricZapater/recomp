package workouts

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestFetchRoutinesAndConvertToPlan(t *testing.T) {
	calls := 0
	hc := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			calls++
			if got := r.Header.Get("api-key"); got != "hevy-secret" {
				t.Fatalf("unexpected api-key header: %q", got)
			}
			if r.URL.Query().Get("page") == "1" {
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"application/json"}},
					Body: io.NopCloser(strings.NewReader(`{
						"page": 1,
						"page_count": 2,
						"routines": [{
							"id": "r-1",
							"title": "Torso A",
							"exercises": [{
								"index": 0,
								"title": "Press Banca",
								"rest_seconds": 120,
								"sets": [
									{"index": 0, "type": "warmup", "reps": 10},
									{"index": 1, "type": "normal", "rep_range": {"start": 6, "end": 8}},
									{"index": 2, "type": "normal", "rep_range": {"start": 6, "end": 8}},
									{"index": 3, "type": "normal", "rep_range": {"start": 6, "end": 8}}
								]
							}]
						}]
					}`)),
				}, nil
			}
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body: io.NopCloser(strings.NewReader(`{
					"page": 2,
					"page_count": 2,
					"routines": [{
						"id": "r-2",
						"title": "Cama",
						"exercises": [{
							"index": 0,
							"title": "Sentadilla",
							"rest_seconds": 0,
							"sets": [
								{"index": 0, "type": "normal", "reps": 8},
								{"index": 1, "type": "normal", "reps": 8}
							]
						}]
					}]
				}`)),
			}, nil
		}),
	}

	client := &HevyClient{
		baseURL:    "https://hevy.test/v1",
		httpClient: hc,
	}

	routines, err := client.FetchRoutines(context.Background(), "hevy-secret")
	if err != nil {
		t.Fatalf("FetchRoutines failed: %v", err)
	}
	if calls != 2 || len(routines) != 2 {
		t.Fatalf("expected 2 pages and 2 routines, got calls=%d len=%d", calls, len(routines))
	}

	p1 := ConvertHevyRoutineToPlan(routines[0])
	if p1.Title != "Torso A" || len(p1.Exercises) != 1 {
		t.Fatalf("unexpected converted routine 1: %+v", p1)
	}
	ex1 := p1.Exercises[0]
	if ex1.Sets != 3 || ex1.Reps != "6-8" || ex1.RestSec != 120 {
		t.Fatalf("expected 3 normal sets 6-8 rest 120s, got %+v", ex1)
	}

	p2 := ConvertHevyRoutineToPlan(routines[1])
	ex2 := p2.Exercises[0]
	if ex2.Sets != 2 || ex2.Reps != "8" || ex2.RestSec != 90 || p2.DurationMinutes != 30 {
		t.Fatalf("expected 2 sets reps=8 rest=90 dur=30, got ex=%+v dur=%d", ex2, p2.DurationMinutes)
	}
}
