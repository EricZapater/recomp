package workouts

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func fptr(v float64) *float64 { return &v }

func httpResp(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func TestHevyClient_UpsertBodyMeasurement_CreateNew(t *testing.T) {
	var gotMethod, gotPath string
	var gotBody map[string]any

	client := &HevyClient{
		baseURL: "https://api.hevyapp.com/v1",
		httpClient: &http.Client{
			Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				if r.Header.Get("api-key") != "test-key" {
					t.Fatalf("expected api-key header, got %q", r.Header.Get("api-key"))
				}
				if r.Method == http.MethodGet && r.URL.Path == "/v1/body_measurements/2026-06-10" {
					return httpResp(http.StatusNotFound, `{"error":"not found"}`), nil
				}
				gotMethod = r.Method
				gotPath = r.URL.Path
				if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
					t.Fatalf("decode body: %v", err)
				}
				return httpResp(http.StatusCreated, ""), nil
			}),
		},
	}

	err := client.UpsertBodyMeasurement(context.Background(), "test-key", "2026-06-10", HevyPutBodyMeasurement{
		WeightKG:   fptr(82.4),
		LeanMassKG: fptr(67.2),
		FatPercent: fptr(18.5),
		NeckCM:     fptr(39.0),
		ShoulderCM: fptr(120.5),
		ChestCM:    fptr(104.0),
		Waist:      fptr(86.5),
		Abdomen:    fptr(89.0),
		Hips:       fptr(98.0),
		LeftThigh:  fptr(58.0),
		RightCalf:  fptr(38.5),
	})
	if err != nil {
		t.Fatalf("UpsertBodyMeasurement failed: %v", err)
	}
	if gotMethod != http.MethodPost || gotPath != "/v1/body_measurements" {
		t.Fatalf("expected POST /v1/body_measurements, got %s %s", gotMethod, gotPath)
	}
	if gotBody["date"] != "2026-06-10" {
		t.Fatalf("expected date 2026-06-10, got %v", gotBody["date"])
	}
	expectedKeys := map[string]float64{
		"weight_kg":    82.4,
		"lean_mass_kg": 67.2,
		"fat_percent":  18.5,
		"neck_cm":      39.0,
		"shoulder_cm":  120.5,
		"chest_cm":     104.0,
		"waist":        86.5,
		"abdomen":      89.0,
		"hips":         98.0,
		"left_thigh":   58.0,
		"right_calf":   38.5,
	}
	for k, want := range expectedKeys {
		got, ok := gotBody[k].(float64)
		if !ok || got != want {
			t.Errorf("key %q: got %v, want %v", k, gotBody[k], want)
		}
	}
	// Ensure no non-existent _cm suffixes were emitted on waist/abdomen/hips/legs
	for _, forbidden := range []string{"waist_cm", "abdomen_cm", "hips_cm", "left_thigh_cm", "right_calf_cm", "body_measurement"} {
		if _, exists := gotBody[forbidden]; exists {
			t.Errorf("unexpected key %q in Hevy POST payload", forbidden)
		}
	}
}

func TestHevyClient_UpsertBodyMeasurement_MergeExistingOnPut(t *testing.T) {
	var gotMethod, gotPath string
	var gotBody map[string]any

	client := &HevyClient{
		baseURL: "https://api.hevyapp.com/v1",
		httpClient: &http.Client{
			Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				if r.Method == http.MethodGet && r.URL.Path == "/v1/body_measurements/2026-06-11" {
					return httpResp(http.StatusOK, `{"date":"2026-06-11","weight_kg":83.0,"chest_cm":105.5,"waist":88.0,"left_bicep_cm":36.5}`), nil
				}
				gotMethod = r.Method
				gotPath = r.URL.Path
				if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
					t.Fatalf("decode body: %v", err)
				}
				return httpResp(http.StatusOK, ""), nil
			}),
		},
	}

	err := client.UpsertBodyMeasurement(context.Background(), "test-key", "2026-06-11", HevyPutBodyMeasurement{
		WeightKG: fptr(82.1),
		Waist:    fptr(86.0),
	})
	if err != nil {
		t.Fatalf("UpsertBodyMeasurement failed: %v", err)
	}
	if gotMethod != http.MethodPut || gotPath != "/v1/body_measurements/2026-06-11" {
		t.Fatalf("expected PUT /v1/body_measurements/2026-06-11, got %s %s", gotMethod, gotPath)
	}
	if gotBody["weight_kg"] != 82.1 {
		t.Errorf("weight_kg: got %v, want 82.1", gotBody["weight_kg"])
	}
	if gotBody["waist"] != 86.0 {
		t.Errorf("waist: got %v, want 86.0", gotBody["waist"])
	}
	if gotBody["chest_cm"] != 105.5 {
		t.Errorf("expected existing chest_cm=105.5 preserved, got %v", gotBody["chest_cm"])
	}
	if gotBody["left_bicep_cm"] != 36.5 {
		t.Errorf("expected existing left_bicep_cm=36.5 preserved, got %v", gotBody["left_bicep_cm"])
	}
}

func TestHevyClient_UpsertBodyMeasurement_Post409FallbackToPut(t *testing.T) {
	getCalls := 0
	putCalled := false
	var putBody map[string]any

	client := &HevyClient{
		baseURL: "https://api.hevyapp.com/v1",
		httpClient: &http.Client{
			Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				switch r.Method {
				case http.MethodGet:
					getCalls++
					if getCalls == 1 {
						return httpResp(http.StatusNotFound, ""), nil
					}
					return httpResp(http.StatusOK, `{"date":"2026-06-12","shoulder_cm":121.0,"right_thigh":59.0}`), nil
				case http.MethodPost:
					return httpResp(http.StatusConflict, `{"error":"already exists"}`), nil
				case http.MethodPut:
					putCalled = true
					_ = json.NewDecoder(r.Body).Decode(&putBody)
					return httpResp(http.StatusOK, ""), nil
				default:
					return httpResp(http.StatusMethodNotAllowed, ""), nil
				}
			}),
		},
	}

	err := client.UpsertBodyMeasurement(context.Background(), "test-key", "2026-06-12", HevyPutBodyMeasurement{
		NeckCM: fptr(38.5),
	})
	if err != nil {
		t.Fatalf("expected 409 fallback to succeed, got %v", err)
	}
	if !putCalled {
		t.Fatalf("expected PUT to be called after POST 409")
	}
	if putBody["shoulder_cm"] != 121.0 || putBody["right_thigh"] != 59.0 || putBody["neck_cm"] != 38.5 {
		t.Fatalf("unexpected merged PUT body: %#v", putBody)
	}
}

func TestHevyClient_FetchBodyMeasurements_Paginated(t *testing.T) {
	client := &HevyClient{
		baseURL: "https://api.hevyapp.com/v1",
		httpClient: &http.Client{
			Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				if r.URL.Query().Get("page") == "1" {
					return httpResp(http.StatusOK, `{"page":1,"page_count":2,"body_measurements":[{"date":"2026-06-12","weight_kg":81.5,"waist":85.0}]}`), nil
				}
				return httpResp(http.StatusOK, `{"page":2,"page_count":2,"body_measurements":[{"date":"2026-06-05","weight_kg":82.2,"neck_cm":39.0}]}`), nil
			}),
		},
	}

	items, err := client.FetchBodyMeasurements(context.Background(), "test-key", 10)
	if err != nil {
		t.Fatalf("FetchBodyMeasurements failed: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("expected 2 items, got %d", len(items))
	}
	if items[0].Date != "2026-06-12" || items[0].Waist == nil || *items[0].Waist != 85.0 {
		t.Fatalf("unexpected item 0: %#v", items[0])
	}
	if items[1].Date != "2026-06-05" || items[1].NeckCM == nil || *items[1].NeckCM != 39.0 {
		t.Fatalf("unexpected item 1: %#v", items[1])
	}
}
