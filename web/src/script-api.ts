import { request } from './api';
import type { Item, TrialOutcome } from './types';

type Processor = { code: string };

const feedPath = (feedId: string) => `/api/feeds/${encodeURIComponent(feedId)}`;

export const getProcessor = (feedId: string, signal: AbortSignal) =>
  request<Processor>(`${feedPath(feedId)}/processor`, { signal });

export const saveProcessor = (
  feedId: string,
  code: string,
  signal: AbortSignal
) =>
  request<Processor>(`${feedPath(feedId)}/processor`, {
    method: 'PUT',
    body: JSON.stringify({ code }),
    signal,
  });

export const getScriptDocs = (signal: AbortSignal) =>
  request<string>('/api/script-docs', { signal });

export const getTrialSamples = (feedId: string, signal: AbortSignal) =>
  request<{ items: Array<Item> }>(`${feedPath(feedId)}/trial/samples`, {
    method: 'POST',
    body: JSON.stringify({}),
    signal,
  });

export const runTrial = (
  feedId: string,
  code: string,
  item: Item,
  signal: AbortSignal
) =>
  request<TrialOutcome>(`${feedPath(feedId)}/trial/run`, {
    method: 'POST',
    body: JSON.stringify({ code, item }),
    signal,
  });
