import { apiFetch } from './client';
import type {
  ImportDefaultsPayload,
  ImportDefaultsResult,
  IntegrationsStatus,
  SyncSources,
  UpdateNutritionPlanPayload,
  UserSettings,
} from '../types/api';

export function fetchSettings(): Promise<UserSettings> {
  return apiFetch('/api/settings');
}

export function updateSettings(payload: Omit<UserSettings, 'user_id' | 'updated_at'>): Promise<UserSettings> {
  return apiFetch('/api/settings', {
    method: 'PUT',
    body: JSON.stringify(payload),
  });
}

export function updateNutritionPlanSettings(payload: UpdateNutritionPlanPayload): Promise<UserSettings> {
  return apiFetch('/api/settings/nutrition-plan', {
    method: 'PATCH',
    body: JSON.stringify(payload),
  });
}

export function importDefaults(payload: ImportDefaultsPayload): Promise<ImportDefaultsResult> {
  return apiFetch('/api/settings/import-defaults', {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export function fetchIntegrations(): Promise<IntegrationsStatus> {
  return apiFetch('/api/integrations');
}

export function updateIntegrations(payload: {
  hevy_api_key?: string;
  clear_hevy?: boolean;
  garmin_email?: string;
  garmin_password?: string;
  clear_garmin?: boolean;
  hevy_enabled?: boolean;
  garmin_enabled?: boolean;
  coros_enabled?: boolean;
  health_connect_enabled?: boolean;
  sync_sources?: SyncSources;
}): Promise<IntegrationsStatus> {
  return apiFetch('/api/integrations', {
    method: 'PUT',
    body: JSON.stringify(payload),
  });
}
