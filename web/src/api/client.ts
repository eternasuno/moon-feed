import type { Settings, SettingsUpdate } from './types';

export class ApiError extends Error {
  constructor(
    readonly code: string,
    message: string,
    readonly status: number,
    readonly field?: string
  ) {
    super(message);
    this.name = 'ApiError';
  }
}

const isRecord = (value: unknown): value is Record<string, unknown> =>
  value !== null && typeof value === 'object';

const readError = async (response: Response): Promise<ApiError> => {
  const fallback = new ApiError(
    response.status === 401 ? 'unauthorized' : 'internal',
    response.statusText || `HTTP ${response.status}`,
    response.status
  );
  let payload: unknown;
  try {
    payload = await response.json();
  } catch {
    return fallback;
  }

  const error = isRecord(payload) ? payload.error : undefined;
  if (
    !isRecord(error) ||
    typeof error.code !== 'string' ||
    typeof error.message !== 'string'
  ) {
    return fallback;
  }

  const field = typeof error.field === 'string' ? error.field : undefined;

  return new ApiError(error.code, error.message, response.status, field);
};

const fetchResponse = async (path: string, init: RequestInit) => {
  const method = (init.method ?? 'GET').toUpperCase();
  const headers = new Headers(init.headers);
  if (method !== 'GET' && method !== 'HEAD' && method !== 'OPTIONS') {
    headers.set('Content-Type', 'application/json');
  }

  try {
    return await fetch(path, {
      ...init,
      headers,
      credentials: 'same-origin',
    });
  } catch (error) {
    if (init.signal?.aborted) {
      throw error;
    }

    const message = error instanceof Error ? error.message : String(error);
    throw new ApiError('network', message, 0);
  }
};

const redirectOnUnauthorized = (path: string) => {
  const pathname = new URL(path, window.location.href).pathname;
  if (
    pathname !== '/api/login' &&
    pathname !== '/api/session' &&
    window.location.pathname !== '/login'
  ) {
    window.location.replace('/login');
  }
};

export const request = async <T>(
  path: string,
  init: RequestInit = {}
): Promise<T> => {
  const response = await fetchResponse(path, init);
  if (!response.ok) {
    if (response.status === 401) {
      redirectOnUnauthorized(path);
    }

    throw await readError(response);
  }

  if (response.status === 204) {
    return undefined as T;
  }

  if (response.headers.get('Content-Type')?.startsWith('text/')) {
    return (await response.text()) as T;
  }

  return response.json();
};

export const login = (password: string) =>
  request<void>('/api/login', {
    method: 'POST',
    body: JSON.stringify({ password }),
  });

export const logout = () => request<void>('/api/logout', { method: 'POST' });

export const getSession = (signal?: AbortSignal) =>
  request<{ authenticated: boolean }>('/api/session', { signal });

export const getSettings = (signal?: AbortSignal) =>
  request<Settings>('/api/settings', { signal });

export const updateSettings = (
  settings: SettingsUpdate,
  signal?: AbortSignal
) =>
  request<Settings>('/api/settings', {
    method: 'PUT',
    body: JSON.stringify(settings),
    signal,
  });
