import { request } from './client';
import type { Feed, FeedInput, FeedPatch } from './types';

const feedsPath = '/api/feeds';

const feedPath = (id: string) => `${feedsPath}/${encodeURIComponent(id)}`;

export const list = (signal?: AbortSignal) =>
  request<Array<Feed>>(feedsPath, { signal });

export const get = (id: string, signal?: AbortSignal) =>
  request<Feed>(feedPath(id), { signal });

export const create = (input: FeedInput, signal?: AbortSignal) =>
  request<Feed>(feedsPath, {
    method: 'POST',
    body: JSON.stringify(input),
    signal,
  });

export const update = (id: string, patch: FeedPatch, signal?: AbortSignal) =>
  request<Feed>(feedPath(id), {
    method: 'PATCH',
    body: JSON.stringify(patch),
    signal,
  });

export const remove = (id: string, signal?: AbortSignal) =>
  request<void>(feedPath(id), { method: 'DELETE', signal });
