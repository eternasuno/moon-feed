import type { JSX } from '@solidjs/web';
import { createSignal, onCleanup, Show } from 'solid-js';
import { ApiError } from '../../api';
import { getUpstreamInfo } from '../../feeds-api';
import { useI18n } from '../../i18n';
import type { Feed, FeedInput, Settings, Source } from '../../types';
import {
  ChannelFields,
  channelFields,
  FeedField,
  OptionFields,
} from './feed-fields';

type FormProps = {
  initial: FeedInput;
  settings: Settings;
  save: (input: FeedInput, signal: AbortSignal) => Promise<Feed>;
  onSaved: (feed: Feed) => void;
};

type SaveError = { status: 'error'; error: unknown; field?: ApiError };
type Result =
  | { status: 'idle' | 'saving' | 'saved' | 'reading' | 'filled' }
  | SaveError;

const sourceFrom = (value: string): Source => ({ kind: 'rss_url', value });

const optionalNumber = (value: FormDataEntryValue | null) =>
  value === '' || value === null ? null : Number(value);

const readFeed = (data: FormData): FeedInput => ({
  name: String(data.get('name')),
  source: sourceFrom(String(data.get('source.value'))),
  channel: {
    title: String(data.get('channel.title')),
    description: String(data.get('channel.description')),
    link: String(data.get('channel.link')),
    language: String(data.get('channel.language')),
    image: String(data.get('channel.image')),
  },
  options: {
    fetch_interval_min: optionalNumber(data.get('options.fetch_interval_min')),
    max_items: optionalNumber(data.get('options.max_items')),
  },
});

const saveError = (error: unknown, data: FormData): SaveError => ({
  status: 'error',
  error,
  field:
    error instanceof ApiError && error.field && data.has(error.field)
      ? error
      : undefined,
});

const fieldError = (result: Result) =>
  result.status === 'error' ? result.field : undefined;

export const FeedForm = (props: FormProps) => {
  const [result, setResult] = createSignal<Result>({ status: 'idle' });
  const busy = () =>
    result().status === 'saving' || result().status === 'reading';
  const controller = new AbortController();
  onCleanup(() => controller.abort());
  const submit: JSX.EventHandler<HTMLFormElement, SubmitEvent> = (event) => {
    event.preventDefault();
    if (busy()) return;

    void saveFeed(
      props,
      new FormData(event.currentTarget),
      controller.signal,
      setResult
    );
  };

  return (
    <form
      class="grid gap-5"
      onSubmit={submit}
      onInput={() => setResult({ status: 'idle' })}
    >
      <fieldset class="grid gap-5" disabled={busy()}>
        <SourceFields
          initial={props.initial}
          error={fieldError(result())}
          reading={result().status === 'reading'}
          onRead={(form) =>
            void readUpstream(form, controller.signal, setResult)
          }
        />
        <ChannelFields
          channel={props.initial.channel}
          error={fieldError(result())}
        />
        <OptionFields
          options={props.initial.options}
          defaults={props.settings.global}
          error={fieldError(result())}
        />
      </fieldset>
      <FormActions result={result()} disabled={busy()} />
    </form>
  );
};

const saveFeed = async (
  props: FormProps,
  data: FormData,
  signal: AbortSignal,
  report: (result: Result) => void
) => {
  report({ status: 'saving' });
  try {
    const feed = await props.save(readFeed(data), signal);
    if (signal.aborted) return;

    report({ status: 'saved' });
    props.onSaved(feed);
  } catch (error) {
    if (!signal.aborted) report(saveError(error, data));
  }
};

const readUpstream = async (
  form: HTMLFormElement,
  signal: AbortSignal,
  report: (result: Result) => void
) => {
  const source = form.elements.namedItem('source.value');
  if (!(source instanceof HTMLInputElement) || !source.reportValidity()) return;

  const data = new FormData(form);
  report({ status: 'reading' });
  try {
    const channel = await getUpstreamInfo(sourceFrom(source.value), signal);
    if (signal.aborted) return;

    for (const field of channelFields) {
      const control = form.elements.namedItem(`channel.${field.key}`);
      if (
        control instanceof HTMLInputElement ||
        control instanceof HTMLTextAreaElement
      ) {
        control.value = channel[field.key];
      }
    }

    report({ status: 'filled' });
  } catch (error) {
    if (!signal.aborted) report(saveError(error, data));
  }
};

const SourceFields = (props: {
  initial: FeedInput;
  error?: ApiError;
  reading: boolean;
  onRead: (form: HTMLFormElement) => void;
}) => {
  const { t } = useI18n();

  return (
    <div class="grid items-end gap-3 sm:grid-cols-[minmax(0,1fr)_auto]">
      <div class="grid gap-4">
        <FeedField
          name="name"
          label="feeds.name"
          value={props.initial.name}
          error={props.error}
          required
        />
        <FeedField
          name="source.value"
          label="feeds.source"
          value={props.initial.source.value}
          error={props.error}
          type="url"
          required
        />
      </div>
      <button
        type="button"
        class="btn"
        onClick={(event) => {
          if (event.currentTarget.form) props.onRead(event.currentTarget.form);
        }}
      >
        {t(props.reading ? 'feeds.readingUpstream' : 'feeds.upstream')}
      </button>
    </div>
  );
};

const FormActions = (props: { result: Result; disabled: boolean }) => {
  const { t, translateError } = useI18n();
  const error = () => {
    const result = props.result;

    return result.status === 'error' && !result.field ? result : undefined;
  };

  return (
    <div class="flex flex-wrap items-center gap-3">
      <button type="submit" class="btn btn-primary" disabled={props.disabled}>
        {t(props.result.status === 'saving' ? 'feeds.saving' : 'feeds.save')}
      </button>
      <Show when={props.result.status === 'saved'}>
        <p class="text-success" role="status">
          {t('feeds.saved')}
        </p>
      </Show>
      <Show when={props.result.status === 'filled'}>
        <p class="text-success" role="status">
          {t('feeds.upstreamLoaded')}
        </p>
      </Show>
      <Show when={error()}>
        {(failure) => (
          <p class="alert alert-error" role="alert">
            {translateError(failure().error)}
          </p>
        )}
      </Show>
    </div>
  );
};
