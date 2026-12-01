export type Source = {
  kind: 'rss_url';
  value: string;
};

export type Channel = {
  title: string;
  description: string;
  link: string;
  language: string;
  image: string;
};

export type Options = {
  fetch_interval_min: number | null;
  max_items: number | null;
};

export type FeedInput = {
  name: string;
  source: Source;
  channel: Channel;
  options: Options;
};

export type FeedState = {
  next_fetch_at: number;
  last_fetch_at: number | null;
  last_success_at: number | null;
  last_error: string | null;
};

export type Feed = FeedInput & {
  id: string;
  state: FeedState;
  has_failed: boolean;
  processing: number;
  created_at: number;
  updated_at: number;
  feed_url: string;
};

export type Item = {
  title: string;
  link: string;
  description: string;
  content: string;
  author: string;
  categories: Array<string> | null;
  pubDate: string;
};

type ItemStatus = 'processed' | 'filtered' | 'failed';

export type Output = {
  id: string;
  status: ItemStatus;
  item: Item;
  error: string | null;
  created_at: number;
  updated_at: number;
};

export type TrackedItem = {
  id: string;
  position: number;
  processing: boolean;
  output: Output | null;
};

export type Settings = {
  global: {
    worker_concurrency: number;
    min_fetch_interval_min: number;
    default_fetch_interval_min: number;
    default_retention: number;
  };
  fetch: {
    user_agent: string;
    timeout_sec: number;
    max_body_bytes: number;
  };
};

export type TrialOutcome = {
  status: ItemStatus;
  output: Item | null;
  error: string | null;
  logs: Array<string> | null;
};
