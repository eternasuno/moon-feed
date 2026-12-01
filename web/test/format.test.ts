import { expect, test } from 'vitest';
import {
  feedHealth,
  formatBytes,
  formatRelative,
  needsAttention,
  safeHttpUrl,
  sourceHost,
} from '../src/format';
import { makeFeed, now } from './fixtures';

const minute = 60_000;

const hour = 60 * minute;

const day = 24 * hour;

test.each([
  { offset: -59_000, expected: 'now' },
  { offset: 59_000, expected: 'now' },
  { offset: -2 * minute, expected: '2 minutes ago' },
  { offset: 3 * minute, expected: 'in 3 minutes' },
  { offset: -3 * hour, expected: '3 hours ago' },
  { offset: 2 * hour, expected: 'in 2 hours' },
  { offset: -day, expected: 'yesterday' },
  { offset: day, expected: 'tomorrow' },
  { offset: -2 * day, expected: '2 days ago' },
  { offset: 3 * day, expected: 'in 3 days' },
  { offset: -60 * day, expected: '2 months ago' },
  { offset: 730 * day, expected: 'in 2 years' },
])(
  'formats an English relative time as "$expected" at offset $offset ms',
  ({ offset, expected }) => {
    expect(formatRelative(now + offset, now, 'en')).toBe(expected);
  }
);

test.each([
  { bytes: 5_242_880, expected: '5 MiB' },
  { bytes: 65_536, expected: '64 KiB' },
  { bytes: 1_536, expected: '1.5 KiB' },
  { bytes: 512, expected: '512 B' },
])('formats $bytes bytes as "$expected"', ({ bytes, expected }) => {
  expect(formatBytes(bytes)).toBe(expected);
});

test.each([
  ['error', true, 'Fetch failed', true, null],
  ['warning', true, null, true, null],
  ['pending', false, null, false, null],
  ['healthy', false, null, false, now],
] as const)(
  'classifies a feed as %s with needsAttention = %s',
  (health, attention, lastError, hasFailed, lastSuccess) => {
    const feed = makeFeed({ has_failed: hasFailed });
    feed.state.last_error = lastError;
    feed.state.last_success_at = lastSuccess;

    expect(feedHealth(feed)).toBe(health);
    expect(needsAttention(feed)).toBe(attention);
  }
);

test.each([
  { source: 'https://example.com:8443/rss?limit=10', host: 'example.com:8443' },
  { source: 'not a URL', host: 'not a URL' },
])('returns "$host" as the source host for "$source"', ({ source, host }) => {
  expect(sourceHost(source)).toBe(host);
});

test.each([
  { source: 'http://example.com/rss', url: 'http://example.com/rss' },
  { source: 'https://example.com', url: 'https://example.com/' },
  { source: 'javascript:void(0)', url: undefined },
  { source: 'ftp://example.com/rss', url: undefined },
  { source: 'not a URL', url: undefined },
  { source: undefined, url: undefined },
])('returns $url from safeHttpUrl($source)', ({ source, url }) => {
  expect(safeHttpUrl(source)).toBe(url);
});
