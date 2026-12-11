import { request } from './client';
import type { ApiToken, ApiTokenInput, CreatedApiToken } from './types';

const tokensPath = '/api/tokens';

export const list = (signal?: AbortSignal) =>
  request<Array<ApiToken>>(tokensPath, { signal });

export const create = (input: ApiTokenInput, signal?: AbortSignal) =>
  request<CreatedApiToken>(tokensPath, {
    method: 'POST',
    body: JSON.stringify(input),
    signal,
  });

export const remove = (id: string, signal?: AbortSignal) =>
  request<void>(`${tokensPath}/${encodeURIComponent(id)}`, {
    method: 'DELETE',
    signal,
  });

export const getApiDocs = (signal?: AbortSignal) =>
  request<string>('/api/api-docs', { signal });
