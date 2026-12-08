import { ApiError, parseDailyTokenLimit } from '../api/client';
import type { Settings, SettingsUpdate } from '../api/types';
import { readSecret } from '../components/secret-field';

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

const readValidSettings = (
  form: HTMLFormElement,
  validationMessage: string,
  submitter: unknown
) => {
  const limit = form.elements.namedItem('llm_daily_token_limit');
  if (!(limit instanceof HTMLInputElement)) return;

  const value = parseDailyTokenLimit(limit.value);
  limit.setCustomValidity(value === undefined ? validationMessage : '');
  const valid = form.checkValidity();

  return valid && value !== undefined
    ? readSettings(submittedData(form, submitter), value)
    : undefined;
};

/** The settings a submit event carries, or undefined when the form is invalid. */
export const readSubmission = (
  event: SubmitEvent,
  validationMessage: string
) =>
  event.currentTarget instanceof HTMLFormElement
    ? readValidSettings(event.currentTarget, validationMessage, event.submitter)
    : undefined;
