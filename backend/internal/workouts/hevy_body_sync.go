package workouts

import (
	"context"
	"fmt"
)

// IsHevyConfigured returns true if the user has a stored Hevy API key (and Hevy is enabled).
func (s *Service) IsHevyConfigured(ctx context.Context, userID string) bool {
	secrets, err := s.repo.GetIntegrationSecrets(ctx, userID)
	if err != nil || secrets == nil {
		return false
	}
	return secrets.HevyEnabled && secrets.HevyAPIKeyEnc != ""
}

// PushBodyMeasurement decrypts the user's Hevy API key and upserts a date's body measurement.
func (s *Service) PushBodyMeasurement(ctx context.Context, userID, dateStr string, patch HevyPutBodyMeasurement) error {
	secrets, err := s.repo.GetIntegrationSecrets(ctx, userID)
	if err != nil {
		return err
	}
	if !secrets.HevyEnabled || secrets.HevyAPIKeyEnc == "" {
		return fmt.Errorf("integració amb Hevy no configurada")
	}
	apiKey, err := s.cipher.Decrypt(secrets.HevyAPIKeyEnc)
	if err != nil {
		return fmt.Errorf("error desxifrant clau Hevy: %w", err)
	}
	return s.hevyClient.UpsertBodyMeasurement(ctx, apiKey, dateStr, patch)
}

// PullBodyMeasurements decrypts the user's Hevy API key and fetches recent body measurements.
func (s *Service) PullBodyMeasurements(ctx context.Context, userID string) ([]HevyBodyMeasurement, error) {
	secrets, err := s.repo.GetIntegrationSecrets(ctx, userID)
	if err != nil {
		return nil, err
	}
	if !secrets.HevyEnabled || secrets.HevyAPIKeyEnc == "" {
		return nil, fmt.Errorf("integració amb Hevy no configurada")
	}
	apiKey, err := s.cipher.Decrypt(secrets.HevyAPIKeyEnc)
	if err != nil {
		return nil, fmt.Errorf("error desxifrant clau Hevy: %w", err)
	}
	return s.hevyClient.FetchBodyMeasurements(ctx, apiKey, 10)
}
