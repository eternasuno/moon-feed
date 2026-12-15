import type { JSX } from '@solidjs/web';
import { createSignal, createUniqueId, Show } from 'solid-js';
import type { ScriptDetail, Settings } from '../../api/types';
import { useI18n } from '../../i18n';
import { FieldError, fieldError } from '../form-fields';
import { InheritableNumberField } from '../inheritable-number-field';

type SettingsProps = {
  initial: ScriptDetail;
  defaults: Settings;
  error: unknown;
};

type LimitsProps = Pick<SettingsProps, 'initial' | 'defaults' | 'error'>;

export const ScriptSettings = (props: SettingsProps) => (
  <div class="@container grid min-w-0 w-full divide-y divide-base-300 rounded-box border border-base-300 bg-base-100">
    <ScheduledRuns initial={props.initial} error={props.error} />
    <RunLimits
      initial={props.initial}
      defaults={props.defaults}
      error={props.error}
    />
    <OutputAuthentication
      initial={props.initial.auth_required}
      defaults={props.defaults}
      error={fieldError(props.error, 'auth_required')}
    />
  </div>
);

const SettingsGroup = (props: { title: string; children: JSX.Element }) => (
  <section class="grid min-w-0 gap-4 p-5 sm:p-6">
    <h2 class="text-base font-semibold">{props.title}</h2>
    {props.children}
  </section>
);

const ScheduledRuns = (props: Pick<SettingsProps, 'initial' | 'error'>) => {
  const { t } = useI18n();
  const id = createUniqueId();
  const error = () => fieldError(props.error, 'status');
  const [scheduled, setScheduled] = createSignal(
    () => props.initial.status === 'active'
  );

  return (
    <div class="grid gap-4 p-5 sm:p-6">
      <label class="flex cursor-pointer items-center gap-3 text-sm font-medium">
        <input
          type="checkbox"
          role="switch"
          class="toggle toggle-primary toggle-sm"
          name="status"
          value="active"
          defaultChecked={props.initial.status === 'active'}
          aria-checked={scheduled() ? 'true' : 'false'}
          onChange={(event) => setScheduled(event.currentTarget.checked)}
          aria-invalid={error() ? 'true' : undefined}
          aria-describedby={error() ? `${id} ${id}-error` : id}
        />
        {t('script.scheduled')}
      </label>
      <p id={id} class="-mt-2 text-sm text-base-content/60">
        {t('script.scheduledHint')}
      </p>
      <FieldError id={`${id}-error`} error={error()} />
    </div>
  );
};

const OutputAuthentication = (props: {
  initial: boolean;
  error: unknown;
  defaults: Settings;
}) => {
  const { t } = useI18n();
  const warningId = createUniqueId();
  const [required, setRequired] = createSignal(() => props.initial, {
    name: 'output authentication required',
  });
  const showWarning = () =>
    required() &&
    (!props.defaults.rss_auth_username || !props.defaults.rss_auth_password);

  return (
    <SettingsGroup title={t('settings.outputAuth')}>
      <label class="flex cursor-pointer items-center gap-3 text-sm font-medium">
        <input
          type="checkbox"
          role="switch"
          class="toggle toggle-primary toggle-sm"
          name="auth_required"
          checked={required()}
          aria-checked={required() ? 'true' : 'false'}
          aria-invalid={props.error ? 'true' : undefined}
          aria-describedby={
            [props.error && `${warningId}-error`, showWarning() && warningId]
              .filter(Boolean)
              .join(' ') || undefined
          }
          onChange={(event) => setRequired(event.currentTarget.checked)}
        />
        {t('script.authRequired')}
      </label>
      <FieldError id={`${warningId}-error`} error={props.error} />
      <Show when={showWarning()}>
        <div
          id={warningId}
          class="alert alert-warning alert-soft block"
          role="status"
        >
          <p>{t('script.authWarning')}</p>
          <a href="/settings" class="link">
            {t('script.authSettings')}
          </a>
        </div>
      </Show>
    </SettingsGroup>
  );
};

const RunLimits = (props: LimitsProps) => {
  const { t } = useI18n();

  return (
    <SettingsGroup title={t('script.limits')}>
      <p class="-mt-2 text-sm text-base-content/60">
        {t('script.limits.hint')}
      </p>
      <div class="grid gap-x-6 gap-y-5 @md:grid-cols-2">
        <InheritableNumberField
          name="interval_min"
          label={t('script.interval')}
          description={t('script.interval.hint')}
          value={props.initial.interval_min}
          global={props.defaults.default_interval_min}
          unit={t('settings.unit.minutes')}
          min={15}
          max={525600}
          error={fieldError(props.error, 'interval_min')}
        />
        <InheritableNumberField
          name="timeout_sec"
          label={t('script.timeout')}
          description={t('script.timeout.hint')}
          value={props.initial.timeout_sec}
          global={props.defaults.default_timeout_sec}
          unit={t('settings.unit.seconds')}
          min={30}
          max={3600}
          error={fieldError(props.error, 'timeout_sec')}
        />
        <StorageLimits {...props} />
      </div>
    </SettingsGroup>
  );
};

const StorageLimits = (props: LimitsProps) => {
  const { t } = useI18n();

  return (
    <>
      <InheritableNumberField
        name="memory_mib"
        label={t('script.memory')}
        description={t('script.memory.hint')}
        value={props.initial.memory_mib}
        global={props.defaults.default_memory_mib}
        unit={t('settings.unit.mib')}
        min={16}
        max={1024}
        error={fieldError(props.error, 'memory_mib')}
      />
      <InheritableNumberField
        name="cache_mib"
        label={t('script.cache')}
        description={t('script.cache.hint')}
        value={props.initial.cache_mib}
        global={props.defaults.default_cache_mib}
        unit={t('settings.unit.mib')}
        min={1}
        max={1024}
        error={fieldError(props.error, 'cache_mib')}
      />
    </>
  );
};
