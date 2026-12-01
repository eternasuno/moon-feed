import type { JSX } from '@solidjs/web';
import { createSignal, onCleanup, Show } from 'solid-js';
import { getUpstreamInfo } from '../../api/feeds';
import type {
  Channel,
  Feed,
  FeedInput,
  Settings,
  Source,
} from '../../api/types';
import { useI18n } from '../../i18n';
import { ErrorAlert } from '../feedback';
import { fieldError, formError } from '../form-fields';
import { Icon } from '../icons';
import { useToast } from '../toast';
import {
  DetailsSection,
  ScheduleSection,
  SourceSection,
} from './feed-form-sections';

type FormProps = {
  mode: 'create' | 'edit';
  initial: FeedInput;
  settings: Settings;
  save: (input: FeedInput, signal: AbortSignal) => Promise<Feed>;
  onSaved: (feed: Feed) => void;
};

type Status = 'idle' | 'saving' | 'reading';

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

const setControl = (form: HTMLFormElement, name: string, value: string) => {
  const control = form.elements.namedItem(name);
  if (
    control instanceof HTMLInputElement ||
    control instanceof HTMLTextAreaElement
  ) {
    control.value = value;
  }
};

const fillChannel = (form: HTMLFormElement, channel: Channel) => {
  setControl(form, 'channel.title', channel.title);
  setControl(form, 'channel.description', channel.description);
  setControl(form, 'channel.link', channel.link);
  setControl(form, 'channel.language', channel.language);
  setControl(form, 'channel.image', channel.image);
  const name = form.elements.namedItem('name');
  if (name instanceof HTMLInputElement && name.value.trim() === '') {
    name.value = channel.title;
  }
};

const useFeedForm = (props: FormProps) => {
  const { t } = useI18n();
  const toast = useToast();
  const [status, setStatus] = createSignal<Status>('idle', {
    name: 'feed form status',
  });
  const [error, setError] = createSignal<unknown>(null, {
    name: 'feed form error',
  });
  const controller = new AbortController();
  onCleanup(() => controller.abort());
  const { signal } = controller;
  const run = async (next: Status, work: () => Promise<void>) => {
    setStatus(next);
    setError(null);
    try {
      await work();
    } catch (failure) {
      if (!signal.aborted) setError(failure);
    } finally {
      if (!signal.aborted) setStatus('idle');
    }
  };
  const save = (form: HTMLFormElement) =>
    run('saving', async () => {
      const feed = await props.save(readFeed(new FormData(form)), signal);
      toast.show(
        t(props.mode === 'create' ? 'feeds.form.created' : 'feeds.form.saved')
      );
      props.onSaved(feed);
    });
  const read = (form: HTMLFormElement) => {
    const source = form.elements.namedItem('source.value');
    if (!(source instanceof HTMLInputElement) || !source.reportValidity()) {
      return;
    }

    void run('reading', async () => {
      fillChannel(
        form,
        await getUpstreamInfo(sourceFrom(source.value), signal)
      );
      toast.show(t('feeds.form.readDone'));
    });
  };

  return { status, error, setError, save, read };
};

export const FeedForm = (props: FormProps) => {
  let formElement: HTMLFormElement | undefined;
  const form = useFeedForm(props);
  const busy = () => form.status() !== 'idle';
  const errorFor = (name: string) => fieldError(form.error(), name);
  const submit: JSX.EventHandler<HTMLFormElement, SubmitEvent> = (event) => {
    event.preventDefault();
    if (!busy()) void form.save(event.currentTarget);
  };

  return (
    <form
      ref={formElement}
      class="grid gap-5"
      onSubmit={submit}
      onInput={() => form.setError(null)}
    >
      <Show when={formError(form.error(), formElement)}>
        {(error) => <ErrorAlert error={error()} />}
      </Show>
      <fieldset class="grid gap-5" disabled={busy()}>
        {/* Fields are uncontrolled; remount them when saved values arrive. */}
        <Show when={props.initial} keyed>
          {(initial) => (
            <>
              <SourceSection
                initial={initial}
                error={errorFor('source.value')}
                reading={form.status() === 'reading'}
                onRead={form.read}
              />
              <DetailsSection initial={initial} errorFor={errorFor} />
              <ScheduleSection
                options={initial.options}
                defaults={props.settings.global}
                errorFor={errorFor}
              />
            </>
          )}
        </Show>
      </fieldset>
      <FormActions
        mode={props.mode}
        saving={form.status() === 'saving'}
        disabled={busy()}
      />
    </form>
  );
};

const FormActions = (props: {
  mode: FormProps['mode'];
  saving: boolean;
  disabled: boolean;
}) => {
  const { t } = useI18n();
  const label = () => {
    if (props.mode === 'create') {
      return t(props.saving ? 'feeds.form.creating' : 'feeds.form.create');
    }

    return t(props.saving ? 'feeds.form.saving' : 'feeds.form.save');
  };

  return (
    <div class="sticky bottom-0 z-10 -mx-1 flex flex-wrap items-center justify-end gap-3 rounded-box border border-base-300 bg-base-100/95 p-3 backdrop-blur">
      <Show when={props.mode === 'create'}>
        <a class="btn btn-ghost" href="/">
          {t('feeds.form.cancel')}
        </a>
      </Show>
      <button type="submit" class="btn btn-primary" disabled={props.disabled}>
        <Show when={props.saving} fallback={<Icon name="save" />}>
          <span class="loading loading-spinner loading-sm" />
        </Show>
        {label()}
      </button>
    </div>
  );
};
