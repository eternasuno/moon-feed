import { request } from './client';
import type { Subscription, SubscriptionInput } from './types';

const subscriptionsPath = '/api/subscriptions';

const subscriptionPath = (id: string) =>
  `${subscriptionsPath}/${encodeURIComponent(id)}`;

export const list = (signal?: AbortSignal) =>
  request<Array<Subscription>>(subscriptionsPath, { signal });

export const get = (id: string, signal?: AbortSignal) =>
  request<Subscription>(subscriptionPath(id), { signal });

export const create = (input: SubscriptionInput, signal?: AbortSignal) =>
  request<Subscription>(subscriptionsPath, {
    method: 'POST',
    body: JSON.stringify(input),
    signal,
  });

export const update = (
  id: string,
  patch: Partial<SubscriptionInput>,
  signal?: AbortSignal
) =>
  request<Subscription>(subscriptionPath(id), {
    method: 'PATCH',
    body: JSON.stringify(patch),
    signal,
  });

export const remove = (id: string, signal?: AbortSignal) =>
  request<void>(subscriptionPath(id), { method: 'DELETE', signal });
