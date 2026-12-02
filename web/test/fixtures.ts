import type {
  ScriptDetail,
  ScriptSummary,
  Settings,
  Stats,
  Subscription,
} from '../src/api/types';

export const now = Date.UTC(2026, 11, 1, 12, 0, 0);

export const makeScript = (
  overrides: Partial<ScriptSummary> = {}
): ScriptSummary => ({
  id: 'script-1',
  name: 'Daily headlines',
  interval_min: 60,
  status: 'succeeded',
  last_started_at: now - 5000,
  last_finished_at: now,
  last_success_at: now,
  last_error: '',
  output_url: '/rss/script-1.xml',
  subscription_ids: ['subscription-1'],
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

export const makeSubscription = (
  overrides: Partial<Subscription> = {}
): Subscription => ({
  id: 'subscription-1',
  name: 'Example News',
  url: 'https://example.com/feed.xml',
  max_items: 20,
  created_at: now,
  used_by: [],
  ...overrides,
});

export const makeStats = (): Stats => ({
  scripts: { total: 0, succeeded: 0, failed: 0 },
  subscriptions: 0,
  running: 0,
  llm: { tokens_today: 0, daily_limit: 0 },
});

export const makeSettings = (): Settings => ({
  concurrency: 2,
  min_interval_min: 15,
  default_interval_min: 60,
  default_max_items: 20,
  run_deadline_sec: 600,
  max_input_bytes: 32 * 1024 * 1024,
  max_output_bytes: 8 * 1024 * 1024,
  user_agent: 'Moonfeed/test',
  fetch_timeout_sec: 30,
  max_body_bytes: 5 * 1024 * 1024,
  cache_max_entry_bytes: 1024 * 1024,
  cache_max_entries: 10_000,
  cache_max_total_bytes: 100 * 1024 * 1024,
  browserless_endpoint: '',
  browserless_token: '',
  llm_base_url: '',
  llm_api_key: '',
  llm_model: '',
  llm_timeout_sec: 120,
  llm_default_max_tokens: 1024,
  llm_max_tokens_cap: 8192,
  llm_daily_token_limit: 0,
});

export const deferred = <T>() => {
  let resolve!: (value: T) => void;
  let reject!: (reason: unknown) => void;
  const promise = new Promise<T>((done, fail) => {
    resolve = done;
    reject = fail;
  });

  return { promise, resolve, reject };
};
