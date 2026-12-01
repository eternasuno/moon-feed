import type { Feed } from './api/types';

const units: ReadonlyArray<[Intl.RelativeTimeFormatUnit, number]> = [
  ['year', 365 * 24 * 3600],
  ['month', 30 * 24 * 3600],
  ['day', 24 * 3600],
  ['hour', 3600],
  ['minute', 60],
];

export const formatRelative = (value: number, now: number, locale: string) => {
  const seconds = (value - now) / 1000;
  const format = new Intl.RelativeTimeFormat(locale, { numeric: 'auto' });
  for (const [unit, size] of units) {
    if (Math.abs(seconds) >= size) {
      return format.format(Math.trunc(seconds / size), unit);
    }
  }

  return format.format(0, 'second');
};

export const formatDateTime = (value: number, locale: string) =>
  new Intl.DateTimeFormat(locale, {
    dateStyle: 'medium',
    timeStyle: 'short',
  }).format(value);

const byteUnits = ['B', 'KiB', 'MiB', 'GiB'] as const;

export const formatBytes = (bytes: number) => {
  let value = bytes;
  let unit = 0;
  while (value >= 1024 && unit < byteUnits.length - 1) {
    value /= 1024;
    unit += 1;
  }

  const rounded = Number.isInteger(value) ? value : Number(value.toFixed(1));

  return `${rounded} ${byteUnits[unit]}`;
};

export type FeedHealth = 'error' | 'warning' | 'pending' | 'healthy';

export const feedHealth = (feed: Feed): FeedHealth => {
  if (feed.state.last_error) return 'error';
  if (feed.has_failed) return 'warning';
  if (feed.state.last_success_at === null) return 'pending';

  return 'healthy';
};

export const needsAttention = (feed: Feed) => {
  const health = feedHealth(feed);

  return health === 'error' || health === 'warning';
};

export const sourceHost = (url: string) => {
  try {
    return new URL(url).host || url;
  } catch {
    return url;
  }
};

export const safeHttpUrl = (value: string | undefined) => {
  if (!value) return undefined;

  try {
    const url = new URL(value);

    return url.protocol === 'https:' || url.protocol === 'http:'
      ? url.href
      : undefined;
  } catch {
    return undefined;
  }
};
