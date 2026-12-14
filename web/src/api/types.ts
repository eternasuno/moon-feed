export type Feed = {
  id: string;
  name: string;
  url: string;
  /** Null follows the global `default_max_items`. */
  max_items: number | null;
  created_at: number;
  used_by: Array<{ id: string; name: string }>;
};

export type FeedInput = {
  name?: string;
  url: string;
  /** Null follows the global `default_max_items`. */
  max_items?: number | null;
};

export type FeedPatch = Partial<FeedInput>;

export type ApiToken = {
  id: string;
  name: string;
  hint: string;
  created_at: number;
  expires_at: number | null;
  last_used_at: number | null;
  expired: boolean;
};

export type ApiTokenInput = Pick<ApiToken, 'name' | 'expires_at'>;

export type CreatedApiToken = ApiToken & { token: string };

type ScriptStatus = 'active' | 'paused';

type ScriptLimits = {
  interval_min: number | null;
  timeout_sec: number | null;
  memory_mib: number | null;
  cache_mib: number | null;
};

export type ScriptSummary = ScriptLimits & {
  id: string;
  name: string;
  status: ScriptStatus;
  state: 'idle' | 'running';
  started_at: number | null;
  next_run_at: number | null;
  last_success_at: number | null;
  last_run: RunSummary | null;
  output_url: string;
  auth_required: boolean;
  feed_ids: Array<string>;
};

export type ScriptDetail = ScriptSummary & {
  code: string;
  last_logs: Array<string>;
};

export type ScriptInput = Partial<ScriptLimits> & {
  name: string;
  code: string;
  status?: ScriptStatus;
  auth_required?: boolean;
  feed_ids: Array<string>;
};

export type ScriptPatch = Partial<ScriptInput>;

export type Stats = {
  scripts: {
    total: number;
    active: number;
    paused: number;
    succeeded: number;
    failed: number;
  };
  feeds: number;
  running: number;
  /** Today's tokens (UTC); a zero limit means unlimited. */
  llm: { tokens_today: number; daily_limit: number };
};

export type RunSummary = {
  id: string;
  started_at: number;
  finished_at: number;
  status: 'succeeded' | 'failed';
  error: string;
  /** Null for failed runs. */
  item_count: number | null;
};

export type RunDetail = RunSummary & { logs: Array<string> };

export type CacheEntry = {
  id: string;
  key: string;
  size_bytes: number;
  created_at: number;
};

export type CachePage = {
  total_count: number;
  total_bytes: number;
  entries: Array<CacheEntry>;
  next_after: string | null;
};

export type CacheEntryDetail = CacheEntry & {
  value: string;
  truncated: boolean;
};

export type TrialRequest = {
  script_id?: string;
  code: string;
  feed_ids: Array<string>;
  timeout_sec?: number | null;
  memory_mib?: number | null;
};

export type TrialResult = {
  ok: boolean;
  error: string;
  logs: Array<string>;
  feed: {
    title: string;
    link: string;
    description: string;
    items: Array<{
      guid: string;
      title: string;
      link: string;
      description: string;
      pub_date: number;
    }>;
  } | null;
  xml: string;
  elapsed_ms: number;
};

export type Settings = {
  concurrency: number;
  default_interval_min: number;
  default_max_items: number;
  default_timeout_sec: number;
  default_memory_mib: number;
  default_cache_mib: number;
  user_agent: string;
  browserless_endpoint: string;
  /** Masked; empty when no token is set. */
  browserless_token: string;
  llm_base_url: string;
  /** Masked; empty when no key is set. */
  llm_api_key: string;
  llm_model: string;
  llm_timeout_sec: number;
  /** Zero means unlimited. Values above Number.MAX_SAFE_INTEGER use bigint. */
  llm_daily_token_limit: number | bigint;
  decision_url: string;
  /** Masked; empty when no key is set. */
  decision_api_key: string;
  decision_model: string;
  rss_auth_username: string;
  /** Masked; empty when no password is set. */
  rss_auth_password: string;
};

/** A null secret keeps the stored one; an empty string clears it. */
export type SettingsUpdate = Omit<
  Settings,
  'browserless_token' | 'llm_api_key' | 'decision_api_key' | 'rss_auth_password'
> & {
  browserless_token?: string | null;
  llm_api_key?: string | null;
  decision_api_key?: string | null;
  rss_auth_password?: string | null;
};
