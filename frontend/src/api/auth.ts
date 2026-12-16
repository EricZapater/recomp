import { apiFetch } from './client';
import type { AuthResponse, HealthStatus, ImportDefaultsPayload, User } from '../types/api';

export function fetchSetupStatus(): Promise<{ needs_setup: boolean }> {
  return apiFetch('/api/auth/setup-status', { skipAuth: true });
}

export function setupMaster(payload: {
  email: string;
  name: string;
  password: string;
  import_defaults: ImportDefaultsPayload;
}): Promise<AuthResponse> {
  return apiFetch('/api/auth/setup', {
    method: 'POST',
    body: JSON.stringify(payload),
    skipAuth: true,
  });
}

export function login(email: string, password: string): Promise<AuthResponse> {
  return apiFetch('/api/auth/login', {
    method: 'POST',
    body: JSON.stringify({ email, password }),
    skipAuth: true,
  });
}

export function logout(refreshToken: string | null): Promise<{ ok: boolean }> {
  return apiFetch('/api/auth/logout', {
    method: 'POST',
    body: JSON.stringify({ refresh_token: refreshToken ?? '' }),
    skipAuth: true,
  });
}

export function fetchMe(): Promise<User> {
  return apiFetch('/api/auth/me');
}

export function changePassword(currentPassword: string, newPassword: string): Promise<{ ok: boolean }> {
  return apiFetch('/api/auth/password', {
    method: 'PATCH',
    body: JSON.stringify({
      current_password: currentPassword,
      new_password: newPassword,
    }),
  });
}

export function fetchHealth(): Promise<HealthStatus> {
  return apiFetch('/api/health', { skipAuth: true });
}
