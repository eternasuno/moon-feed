import type {
  Feed,
  Item,
  Settings,
  TrackedItem,
  TrialOutcome,
} from '../src/api/types';

export const now = Date.UTC(2026, 11, 1, 12, 0, 0);

export const makeFeed = (overrides: Partial<Feed> = {}): Feed => ({
  id: 'feed-1',
  name: 'Example News',
  source: { kind: 'rss_url', value: 'https://example.com/feed.xml' },
  channel: {
    title: 'Example News',
    description: 'All the news',
    link: 'https://example.com/',
    language: 'en',
    image: '',
  },
  options: { fetch_interval_min: null, max_items: null },
  state: {
    next_fetch_at: now + 30 * 60_000,
    last_fetch_at: now - 30 * 60_000,
    last_success_at: now - 30 * 60_000,
    last_error: null,
  },
  has_failed: false,
  processing: 0,
  feed_url: 'http://localhost:5173/feeds/feed-1.xml',
  ...overrides,
});

export const makeSettings = (): Settings => ({
  global: {
    worker_concurrency: 2,
    min_fetch_interval_min: 15,
    default_fetch_interval_min: 60,
    default_retention: 50,
  },
  fetch: {
    user_agent: 'Moonfeed/test',
    timeout_sec: 30,
    max_body_bytes: 5 * 1024 * 1024,
  },
});

export const makeItem = (overrides: Partial<Item>): Item => ({
  title: 'First post',
  link: 'https://example.com/posts/1',
  description: 'Summary',
  content: '<p>Body</p>',
  author: '',
  categories: null,
  pubDate: 'Mon, 30 Nov 2026 10:00:00 GMT',
  ...overrides,
});

export const makeTracked = (
  id: string,
  position: number,
  status: 'processed' | 'processing' | 'failed',
  item: Partial<Item> = {}
): TrackedItem => ({
  id,
  position,
  processing: status === 'processing',
  output:
    status === 'processing'
      ? null
      : {
          status,
          item: makeItem(item),
          error: status === 'failed' ? 'script:3: boom' : null,
        },
});

export const baseOutcome: TrialOutcome = {
  status: 'processed',
  output: null,
  error: null,
  logs: null,
};

export const deferred = <T>() => {
  let resolve!: (value: T) => void;
  let reject!: (reason: unknown) => void;
  const promise = new Promise<T>((done, fail) => {
    resolve = done;
    reject = fail;
  });

  return { promise, resolve, reject };
};
