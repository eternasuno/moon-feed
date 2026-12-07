import { expect, test } from 'vitest';
import { formatRelative, safeHttpUrl } from '../src/format';
import { now } from './fixtures';

const minute = 60_000;

const hour = 60 * minute;

const day = 24 * hour;

test.each([
  { offset: -59_000, expected: '59 seconds ago' },
  { offset: 0, expected: 'now' },
  { offset: 59_000, expected: 'in 59 seconds' },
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
  { source: 'http://example.com/rss', url: 'http://example.com/rss' },
  { source: 'https://example.com', url: 'https://example.com/' },
  { source: 'javascript:void(0)', url: undefined },
  { source: 'ftp://example.com/rss', url: undefined },
  { source: 'not a URL', url: undefined },
  { source: undefined, url: undefined },
])('returns $url from safeHttpUrl($source)', ({ source, url }) => {
  expect(safeHttpUrl(source)).toBe(url);
});
