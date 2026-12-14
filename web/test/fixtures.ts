import { vi } from 'vitest';
import * as scripts from '../src/api/scripts';
import type {
  Feed,
  RunSummary,
  ScriptDetail,
  ScriptSummary,
  Settings,
  SettingsUpdate,
  Stats,
  TrialResult,
} from '../src/api/types';

export const now = Date.UTC(2026, 11, 1, 12, 0, 0);

export const makeRun = (overrides: Partial<RunSummary> = {}): RunSummary => ({
  id: 'run-1',
  started_at: now - 5000,
  finished_at: now,
  status: 'succeeded',
  error: '',
  item_count: 2,
  ...overrides,
});

export const makeScript = (
  overrides: Partial<ScriptSummary> = {}
): ScriptSummary => ({
  id: 'script-1',
  name: 'Daily headlines',
  interval_min: 60,
  status: 'active',
  state: 'idle',
  started_at: null,
  next_run_at: now + 3600000,
  last_success_at: now,
  last_run: makeRun(),
  timeout_sec: null,
  memory_mib: null,
  cache_mib: null,
  output_url: '/rss/script-1.xml',
  auth_required: false,
  feed_ids: ['feed-1'],
  ...overrides,
});

export const makeScriptDetail = (
  overrides: Partial<ScriptDetail> = {}
): ScriptDetail => ({
  ...makeScript(),
  code: 'return { items = {} }',
  last_logs: ['scheduled run finished'],
  ...overrides,
});

export const makeFeed = (overrides: Partial<Feed> = {}): Feed => ({
  id: 'feed-1',
  name: 'Example News',
  url: 'https://example.com/feed.xml',
  max_items: 20,
  created_at: now,
  used_by: [],
  ...overrides,
});

export const makeStats = (): Stats => ({
  scripts: { total: 0, active: 0, paused: 0, succeeded: 0, failed: 0 },
  feeds: 0,
  running: 0,
  llm: { tokens_today: 0, daily_limit: 0 },
});

export const makeSettings = (): Settings => ({
  concurrency: 2,
  default_interval_min: 60,
  default_max_items: 20,
  default_timeout_sec: 600,
  default_memory_mib: 128,
  default_cache_mib: 100,
  user_agent: 'Moonfeed/test',
  browserless_endpoint: '',
  browserless_token: '',
  llm_base_url: '',
  llm_api_key: '',
  llm_model: '',
  llm_timeout_sec: 120,
  decision_url: '',
  decision_api_key: '',
  decision_model: '',
  rss_auth_username: '',
  rss_auth_password: '',
  llm_daily_token_limit: 0,
});

export const unchangedSettings = (settings: Settings): SettingsUpdate => ({
  ...settings,
  browserless_token: null,
  llm_api_key: null,
  decision_api_key: null,
  rss_auth_password: null,
});

export const trialSuccess: TrialResult = {
  ok: true,
  error: '',
  logs: ['trial log'],
  feed: {
    title: 'Trial feed',
    link: 'https://example.com/',
    description: 'Trial description',
    items: [
      {
        guid: '1',
        title: 'Headline',
        link: 'https://example.com/news',
        description: '<strong>Preview</strong>',
        pub_date: now,
      },
      {
        guid: '2',
        title: 'Mail item',
        link: 'mailto:news@example.com',
        description: '',
        pub_date: Date.UTC(2026, 11, 2, 12),
      },
    ],
  },
  xml: '<rss><channel /></rss>',
  elapsed_ms: 19,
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

export const stubFetch = () => {
  const fetchMock = vi.fn<typeof fetch>();
  vi.stubGlobal('fetch', fetchMock);

  return fetchMock;
};

export const mockScriptDetail = (detail: ScriptDetail) => {
  vi.mocked(scripts.get).mockResolvedValue(detail);
  vi.mocked(scripts.update).mockImplementation(async (_id, patch) => ({
    ...detail,
    ...patch,
  }));
};
