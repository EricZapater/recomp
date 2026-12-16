import type { AuthResponse } from '../types/api';

const ACCESS_TOKEN_KEY = 'recomp_access_token';
const REFRESH_TOKEN_KEY = 'recomp_refresh_token';

export class ApiError extends Error {
  status: number;

  constructor(status: number, message: string) {
    super(message);
    this.status = status;
  }
}

export function getAccessToken(): string | null {
  return localStorage.getItem(ACCESS_TOKEN_KEY);
}

export function getRefreshToken(): string | null {
  return localStorage.getItem(REFRESH_TOKEN_KEY);
}

export function setTokens(accessToken: string, refreshToken: string): void {
  localStorage.setItem(ACCESS_TOKEN_KEY, accessToken);
  localStorage.setItem(REFRESH_TOKEN_KEY, refreshToken);
}

export function clearTokens(): void {
  localStorage.removeItem(ACCESS_TOKEN_KEY);
  localStorage.removeItem(REFRESH_TOKEN_KEY);
}

let onSessionExpired: (() => void) | null = null;
export function setOnSessionExpired(handler: () => void): void {
  onSessionExpired = handler;
}

let refreshPromise: Promise<AuthResponse | null> | null = null;

async function refreshSessionOnce(): Promise<AuthResponse | null> {
  if (refreshPromise) {
    return refreshPromise;
  }

  const refreshToken = getRefreshToken();
  if (!refreshToken) {
    return null;
  }

  refreshPromise = (async () => {
    try {
      const resp = await fetch('/api/auth/refresh', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ refresh_token: refreshToken }),
      });
      if (!resp.ok) {
        clearTokens();
        onSessionExpired?.();
        return null;
      }
      const data = (await resp.json()) as AuthResponse;
      setTokens(data.access_token, data.refresh_token);
      return data;
    } catch {
      return null;
    } finally {
      refreshPromise = null;
    }
  })();

  return refreshPromise;
}

export interface RequestOptions extends RequestInit {
  skipAuth?: boolean;
}

async function parseErrorMessage(resp: Response): Promise<string> {
  try {
    const body = (await resp.json()) as { error?: string };
    if (body?.error) return body.error;
  } catch {
    // ignore invalid JSON
  }
  return `Error HTTP ${resp.status}`;
}

export async function apiFetchResponse(path: string, options: RequestOptions = {}): Promise<Response> {
  const { skipAuth = false, headers: customHeaders, ...rest } = options;

  const buildHeaders = (token: string | null): Headers => {
    const h = new Headers(customHeaders);
    if (!h.has('Content-Type') && !(rest.body instanceof FormData)) {
      h.set('Content-Type', 'application/json');
    }
    if (!skipAuth && token) {
      h.set('Authorization', `Bearer ${token}`);
    }
    return h;
  };

  let resp = await fetch(path, {
    ...rest,
    headers: buildHeaders(getAccessToken()),
  });

  if (resp.status === 401 && !skipAuth && getRefreshToken()) {
    const refreshed = await refreshSessionOnce();
    if (refreshed) {
      resp = await fetch(path, {
        ...rest,
        headers: buildHeaders(refreshed.access_token),
      });
    } else {
      throw new ApiError(401, 'Sessió caducada. Torna a iniciar sessió.');
    }
  }

  if (!resp.ok) {
    throw new ApiError(resp.status, await parseErrorMessage(resp));
  }

  return resp;
}

export async function apiFetch<T>(path: string, options: RequestOptions = {}): Promise<T> {
  const resp = await apiFetchResponse(path, options);
  if (resp.status === 204) {
    return undefined as T;
  }
  return (await resp.json()) as T;
}
