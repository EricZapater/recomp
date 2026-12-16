import { apiFetch } from './client';
import type { AdminCreateUserPayload, AdminUpdateUserPayload, User } from '../types/api';

export async function listUsers(): Promise<User[]> {
  const res = await apiFetch<{ users: User[] }>('/api/admin/users');
  return res.users;
}

export function createUser(payload: AdminCreateUserPayload): Promise<User> {
  return apiFetch('/api/admin/users', {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export function updateUser(userId: string, payload: AdminUpdateUserPayload): Promise<User> {
  return apiFetch(`/api/admin/users/${encodeURIComponent(userId)}`, {
    method: 'PATCH',
    body: JSON.stringify(payload),
  });
}

export function resetUserPassword(userId: string, newPassword: string): Promise<{ ok: boolean }> {
  return apiFetch(`/api/admin/users/${encodeURIComponent(userId)}/reset-password`, {
    method: 'POST',
    body: JSON.stringify({ new_password: newPassword }),
  });
}

export function deleteUser(userId: string): Promise<{ ok: boolean }> {
  return apiFetch(`/api/admin/users/${encodeURIComponent(userId)}`, {
    method: 'DELETE',
  });
}
