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
  if (!isRecord(error)) {
    return fallback;
  }

  const { code, message, field } = error;
  if (typeof code !== 'string' || typeof message !== 'string') {
    return fallback;
  }

  return new ApiError(
    code,
    message,
    response.status,
    typeof field === 'string' ? field : undefined
  );
};

let redirectingToLogin = false;

export const isRedirectingToLogin = () => redirectingToLogin;

const redirectOnUnauthorized = (path: string) => {
  if (path === '/api/login' || path === '/api/session') {
    return;
  }

  if (window.location.pathname !== '/login') {
    redirectingToLogin = true;
    window.location.replace('/login');
  }
};

const fetchResponse = async (path: string, init: RequestInit) => {
  const { signal } = init;
  const method = (init.method ?? 'GET').toUpperCase();
  const headers = new Headers(init.headers);
  if (method !== 'GET' && method !== 'HEAD' && method !== 'OPTIONS') {
    headers.set('Content-Type', 'application/json');
  }

  try {
    signal?.throwIfAborted();

    return await fetch(path, { ...init, headers, credentials: 'same-origin' });
  } catch (error) {
    signal?.throwIfAborted();
    const message = error instanceof Error ? error.message : String(error);
    throw new ApiError('network', message, 0);
  }
};

export const parseDailyTokenLimit = (input: string) => {
  if (!/^[0-9]+$/.test(input)) return undefined;

  const value = BigInt(input);
  if (value > 9223372036854775807n) return undefined;

  return value <= Number.MAX_SAFE_INTEGER ? Number(value) : value;
};

const parseSettings = (json: string): Settings => {
  const quoted = json.replace(
    /("(?:[^"\\]|\\[\s\S])*")(?:(\s*:\s*)(0|[1-9][0-9]*)(?=\s*[,}]))?/g,
    (token, key, separator, digits) => {
      if (digits === undefined) return token;
      if (JSON.parse(key) !== 'llm_daily_token_limit') return token;

      return `${key}${separator}{"digits":"${digits}"}`;
    }
  );
  const settings = JSON.parse(quoted);
  const raw = settings?.llm_daily_token_limit;
  const limit =
    isRecord(raw) && typeof raw.digits === 'string'
      ? parseDailyTokenLimit(raw.digits)
      : undefined;
  if (limit === undefined) throw new SyntaxError('Invalid daily token limit');

  return { ...settings, llm_daily_token_limit: limit };
};

const readSuccess = async (
  response: Response,
  signal: AbortSignal | null | undefined,
  path: string
) => {
  if (response.status === 204) {
    return undefined;
  }

  try {
    if (response.headers.get('Content-Type')?.startsWith('text/')) {
      return await response.text();
    }

    if (path === '/api/settings') {
      return parseSettings(await response.text());
    }

    return await response.json();
  } catch (error) {
    signal?.throwIfAborted();
    if (error instanceof SyntaxError) {
      throw new ApiError('internal', 'Invalid JSON response', response.status);
    }

    throw new ApiError('network', 'Could not read the response', 0);
  }
};

export async function request<T>(path: string, init?: RequestInit): Promise<T>;

export async function request(
  path: string,
  init: RequestInit = {}
): Promise<unknown> {
  const { signal } = init;
  const response = await fetchResponse(path, init);
  signal?.throwIfAborted();
  if (!response.ok) {
    const error = await readError(response);
    signal?.throwIfAborted();
    if (response.status === 401) {
      redirectOnUnauthorized(path);
    }

    throw error;
  }

  const data: unknown = await readSuccess(response, signal, path);
  signal?.throwIfAborted();

  return data;
}

export const login = (password: string, signal?: AbortSignal) =>
  request<void>('/api/login', {
    method: 'POST',
    body: JSON.stringify({ password }),
    signal,
  });

export const logout = (signal?: AbortSignal) =>
  request<void>('/api/logout', { method: 'POST', signal });

export const getSession = (signal?: AbortSignal) =>
  request<{ authenticated: boolean }>('/api/session', { signal });

export const getSettings = (signal?: AbortSignal) =>
  request<Settings>('/api/settings', { signal });

const encodeSettings = (settings: SettingsUpdate) => {
  const { llm_daily_token_limit: limit, ...fields } = settings;
  if (parseDailyTokenLimit(String(limit)) === undefined) {
    throw new ApiError('validation', '', 422, 'llm_daily_token_limit');
  }

  if (typeof limit === 'number' && Number.isSafeInteger(limit)) {
    return JSON.stringify(settings);
  }

  if (typeof limit !== 'bigint') {
    throw new ApiError('validation', '', 422, 'llm_daily_token_limit');
  }

  return `${JSON.stringify(fields).slice(0, -1)},"llm_daily_token_limit":${limit}}`;
};

export const updateSettings = async (
  settings: SettingsUpdate,
  signal?: AbortSignal
) =>
  request<Settings>('/api/settings', {
    method: 'PUT',
    body: encodeSettings(settings),
    signal,
  });
