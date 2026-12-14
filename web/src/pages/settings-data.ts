import { ApiError } from '../api/client';
import type { Settings, SettingsUpdate } from '../api/types';
import { clearField, readSecret } from '../components/secret-field';

const readSettings = (
  data: FormData,
  dailyTokenLimit: Settings['llm_daily_token_limit']
): SettingsUpdate => ({
  concurrency: Number(data.get('concurrency')),
  default_interval_min: Number(data.get('default_interval_min')),
  default_max_items: Number(data.get('default_max_items')),
  default_timeout_sec: Number(data.get('default_timeout_sec')),
  default_memory_mib: Number(data.get('default_memory_mib')),
  default_cache_mib: Number(data.get('default_cache_mib')),
  user_agent: String(data.get('user_agent')),
  browserless_endpoint: String(data.get('browserless_endpoint')).trim(),
  browserless_token: readSecret(data, 'browserless_token'),
  llm_base_url: String(data.get('llm_base_url')).trim(),
  llm_api_key: readSecret(data, 'llm_api_key'),
  llm_model: String(data.get('llm_model')).trim(),
  llm_timeout_sec: Number(data.get('llm_timeout_sec')),
  llm_daily_token_limit: dailyTokenLimit,
  decision_url: String(data.get('decision_url')).trim(),
  decision_api_key: readSecret(data, 'decision_api_key'),
  decision_model: String(data.get('decision_model')).trim(),
  rss_auth_username: String(data.get('rss_auth_username')),
  rss_auth_password: readSecret(data, 'rss_auth_password'),
});

export const rejectedInput = (form: HTMLFormElement, error: unknown) => {
  if (!(error instanceof ApiError) || !error.field) return;

  const input = form.elements.namedItem(error.field);

  return input instanceof HTMLInputElement ? input : undefined;
};

const submittedData = (form: HTMLFormElement, submitter: unknown) => {
  const data = new FormData(form);
  // A delete button submits its own name, e.g. llm_api_key_clear.
  if (submitter instanceof HTMLButtonElement && submitter.name) {
    data.append(submitter.name, submitter.value);
  }

  return data;
};

const parseLimitInThousands = (input: string) => {
  const value = input.trim();
  if (!/^[0-9]+(\.[0-9])?$/.test(value)) return;

  const [whole, fraction = '0'] = value.split('.');
  const tokens = BigInt(whole) * 1000n + BigInt(fraction) * 100n;
  if (tokens > 9_223_372_036_854_775_807n) return;

  return tokens <= Number.MAX_SAFE_INTEGER ? Number(tokens) : tokens;
};

const validateLLM = (
  form: HTMLFormElement,
  data: FormData,
  hasSavedKey: boolean,
  message: string
) => {
  const model = form.elements.namedItem('llm_model');
  const key = form.elements.namedItem('llm_api_key');
  if (
    !(model instanceof HTMLInputElement) ||
    !(key instanceof HTMLInputElement)
  ) {
    return;
  }

  const required = String(data.get('llm_base_url')).trim() !== '';
  const deleting = data.has(clearField('llm_api_key'));
  const missingKey = deleting || (!key.value && !hasSavedKey);
  model.setCustomValidity(required && !model.value.trim() ? message : '');
  key.setCustomValidity(required && missingKey ? message : '');
};

export const readValidSettings = (
  form: HTMLFormElement,
  validationMessage: string,
  requiredMessage: string,
  hasSavedKey: boolean,
  submitter: unknown
) => {
  const limit = form.elements.namedItem('llm_daily_token_limit');
  if (!(limit instanceof HTMLInputElement)) return;

  const data = submittedData(form, submitter);
  validateLLM(form, data, hasSavedKey, requiredMessage);
  const value = parseLimitInThousands(limit.value);
  limit.setCustomValidity(value === undefined ? validationMessage : '');
  const valid = form.checkValidity();

  return valid && value !== undefined ? readSettings(data, value) : undefined;
};
