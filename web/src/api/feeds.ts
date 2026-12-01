import { request } from './client';
import type { Channel, Feed, FeedInput, Source, TrackedItem } from './types';

const feedsPath = '/api/feeds';
const feedPath = (id: string) => `${feedsPath}/${encodeURIComponent(id)}`;

export const getFeeds = (signal: AbortSignal) =>
  request<Array<Feed>>(feedsPath, { signal });

export const getFeed = (id: string, signal: AbortSignal) =>
  request<Feed>(feedPath(id), { signal });

export const getFeedItems = (id: string, signal: AbortSignal) =>
  request<Array<TrackedItem>>(`${feedPath(id)}/items`, { signal });

export const createFeed = (input: FeedInput, signal: AbortSignal) =>
  request<Feed>(feedsPath, {
    method: 'POST',
    body: JSON.stringify(input),
    signal,
  });

export const updateFeed = (id: string, input: FeedInput, signal: AbortSignal) =>
  request<Feed>(feedPath(id), {
    method: 'PATCH',
    body: JSON.stringify(input),
    signal,
  });

export const deleteFeed = (id: string, signal: AbortSignal) =>
  request<void>(feedPath(id), { method: 'DELETE', signal });

export const getUpstreamInfo = (source: Source, signal: AbortSignal) =>
  request<Channel>('/api/upstream-info', {
    method: 'POST',
    body: JSON.stringify(source),
    signal,
  });
