import { Show } from 'solid-js';
import type { FeedInput, Settings } from '../../api/types';
import { useI18n } from '../../i18n';
import { NumberField, TextAreaField, TextField } from '../form-fields';
import { Icon } from '../icons';
import { Section } from '../page-header';

export const SourceSection = (props: {
  initial: FeedInput;
  error?: unknown;
  reading: boolean;
  onRead: (form: HTMLFormElement) => void;
}) => {
  const { t } = useI18n();

  return (
    <Section
      title={t('feeds.form.source')}
      description={t('feeds.form.sourceHint')}
    >
      <div class="grid items-start gap-3 sm:grid-cols-[minmax(0,1fr)_auto]">
        <TextField
          name="source.value"
          label={t('feeds.form.sourceUrl')}
          type="url"
          value={props.initial.source.value}
          placeholder="https://example.com/feed.xml"
          error={props.error}
          required
        />
        <button
          type="button"
          class="btn btn-secondary sm:mt-7"
          onClick={(event) => {
            const owner = event.currentTarget.form;
            if (owner) props.onRead(owner);
          }}
        >
          <Show when={props.reading} fallback={<Icon name="refresh" />}>
            <span class="loading loading-spinner loading-sm" />
          </Show>
          {t(props.reading ? 'feeds.form.reading' : 'feeds.form.read')}
        </button>
      </div>
    </Section>
  );
};

type ErrorFor = (name: string) => unknown;

export const DetailsSection = (props: {
  initial: FeedInput;
  errorFor: ErrorFor;
}) => {
  const { t } = useI18n();

  return (
    <Section
      title={t('feeds.form.channel')}
      description={t('feeds.form.channelHint')}
    >
      <TextField
        name="name"
        label={t('feeds.form.name')}
        hint={t('feeds.form.nameHint')}
        value={props.initial.name}
        error={props.errorFor('name')}
        required
      />
      <div class="grid gap-4 sm:grid-cols-2">
        <TextField
          name="channel.title"
          label={t('feeds.form.channelTitle')}
          value={props.initial.channel.title}
          error={props.errorFor('channel.title')}
        />
        <TextField
          name="channel.link"
          label={t('feeds.form.channelLink')}
          type="url"
          value={props.initial.channel.link}
          error={props.errorFor('channel.link')}
        />
      </div>
      <TextAreaField
        name="channel.description"
        label={t('feeds.form.channelDescription')}
        value={props.initial.channel.description}
        error={props.errorFor('channel.description')}
      />
      <ChannelExtras initial={props.initial} errorFor={props.errorFor} />
    </Section>
  );
};

const ChannelExtras = (props: { initial: FeedInput; errorFor: ErrorFor }) => {
  const { t } = useI18n();

  return (
    <div class="grid gap-4 sm:grid-cols-[10rem_minmax(0,1fr)]">
      <TextField
        name="channel.language"
        label={t('feeds.form.channelLanguage')}
        value={props.initial.channel.language}
        placeholder="en"
        error={props.errorFor('channel.language')}
      />
      <TextField
        name="channel.image"
        label={t('feeds.form.channelImage')}
        type="url"
        value={props.initial.channel.image}
        error={props.errorFor('channel.image')}
      />
    </div>
  );
};

export const ScheduleSection = (props: {
  options: FeedInput['options'];
  defaults: Settings['global'];
  errorFor: ErrorFor;
}) => {
  const { t } = useI18n();

  return (
    <Section
      title={t('feeds.form.schedule')}
      description={t('feeds.form.scheduleHint')}
    >
      <div class="grid gap-4 sm:grid-cols-2">
        <NumberField
          name="options.fetch_interval_min"
          label={t('feeds.form.interval')}
          unit={t('feeds.form.minutes')}
          value={props.options.fetch_interval_min}
          min={props.defaults.min_fetch_interval_min}
          placeholder={t('feeds.form.default', {
            value: props.defaults.default_fetch_interval_min,
          })}
          error={props.errorFor('options.fetch_interval_min')}
        />
        <NumberField
          name="options.max_items"
          label={t('feeds.form.retention')}
          unit={t('feeds.form.items')}
          value={props.options.max_items}
          min={1}
          max={500}
          placeholder={t('feeds.form.default', {
            value: props.defaults.default_retention,
          })}
          error={props.errorFor('options.max_items')}
        />
      </div>
    </Section>
  );
};
