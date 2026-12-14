import { request } from './client';
import type {
  RunDetail,
  RunSummary,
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

export const runNow = (id: string, signal?: AbortSignal) =>
  request<void>(`${scriptPath(id)}/run`, { method: 'POST', signal });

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

export const listRuns = (id: string, signal?: AbortSignal) =>
  request<Array<RunSummary>>(`${scriptPath(id)}/runs`, { signal });

export const getRun = (id: string, runId: string, signal?: AbortSignal) =>
  request<RunDetail>(`${scriptPath(id)}/runs/${encodeURIComponent(runId)}`, {
    signal,
  });
