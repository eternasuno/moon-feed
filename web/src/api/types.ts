export type Subscription = {
  id: string;
  name: string;
  url: string;
  /** Null follows the global `default_max_items`. */
  max_items: number | null;
  created_at: number;
  used_by: Array<{ id: string; name: string }>;
};

export type SubscriptionInput = {
  name?: string;
  url: string;
  /** Null follows the global `default_max_items`. */
  max_items: number | null;
};

export type ScriptSummary = {
  id: string;
  name: string;
  /** Null follows the global `default_interval_min`. */
  interval_min: number | null;
  status: 'never' | 'running' | 'succeeded' | 'failed';
  last_started_at: number | null;
  last_finished_at: number | null;
  last_success_at: number | null;
  last_error: string;
  output_url: string;
  subscription_ids: Array<string>;
};

export type ScriptDetail = ScriptSummary & {
  code: string;
  last_logs: Array<string>;
};

export type ScriptInput = {
  name: string;
  code: string;
  /** Null follows the global `default_interval_min`. */
  interval_min: number | null;
  subscription_ids: Array<string>;
};

export type ScriptPatch = Partial<ScriptInput>;

export type Stats = {
  scripts: { total: number; succeeded: number; failed: number };
  subscriptions: number;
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

export type TrialRequest = {
  script_id?: string;
  code: string;
  subscription_ids: Array<string>;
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
  min_interval_min: number;
  default_interval_min: number;
  default_max_items: number;
  run_deadline_sec: number;
  max_input_bytes: number;
  max_output_bytes: number;
  user_agent: string;
  fetch_timeout_sec: number;
  max_body_bytes: number;
  cache_max_entry_bytes: number;
  cache_max_entries: number;
  cache_max_total_bytes: number;
  browserless_endpoint: string;
  /** Masked; empty when no token is set. */
  browserless_token: string;
  llm_base_url: string;
  /** Masked; empty when no key is set. */
  llm_api_key: string;
  llm_model: string;
  llm_timeout_sec: number;
  llm_default_max_tokens: number;
  llm_max_tokens_cap: number;
  /** Zero means unlimited. */
  llm_daily_token_limit: number;
};

/** A null secret keeps the stored one; an empty string clears it. */
export type SettingsUpdate = Omit<
  Settings,
  'browserless_token' | 'llm_api_key'
> & {
  browserless_token: string | null;
  llm_api_key: string | null;
};

export type ErrorResponse = {
  error: { code: string; message: string; field?: string };
};
