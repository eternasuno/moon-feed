import { request } from './client';
import type {
  ScriptDetail,
  ScriptInput,
  ScriptPatch,
  ScriptSummary,
  Stats,
  TrialRequest,
  TrialResult,
} from './types';

const scriptsPath = '/api/scripts';

const scriptPath = (id: string) => `${scriptsPath}/${encodeURIComponent(id)}`;

export const list = (signal?: AbortSignal) =>
  request<Array<ScriptSummary>>(scriptsPath, { signal });

export const get = (id: string, signal?: AbortSignal) =>
  request<ScriptDetail>(scriptPath(id), { signal });

export const create = (input: ScriptInput, signal?: AbortSignal) =>
  request<ScriptDetail>(scriptsPath, {
    method: 'POST',
    body: JSON.stringify(input),
    signal,
  });

export const update = (id: string, patch: ScriptPatch, signal?: AbortSignal) =>
  request<ScriptDetail>(scriptPath(id), {
    method: 'PATCH',
    body: JSON.stringify(patch),
    signal,
  });

export const remove = (id: string, signal?: AbortSignal) =>
  request<void>(scriptPath(id), { method: 'DELETE', signal });

export const stats = (signal?: AbortSignal) =>
  request<Stats>('/api/stats', { signal });

export const trial = (input: TrialRequest, signal?: AbortSignal) =>
  request<TrialResult>('/api/trial', {
    method: 'POST',
    body: JSON.stringify(input),
    signal,
  });

export const getScriptDocs = (signal?: AbortSignal) =>
  request<string>('/api/script-docs', { signal });
