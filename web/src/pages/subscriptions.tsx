import {
  createMemo,
  createSignal,
  For,
  onCleanup,
  refresh,
  Show,
} from 'solid-js';
import { getSettings } from '../api/client';
import { list, remove } from '../api/subscriptions';
import type { Subscription } from '../api/types';
import { ConfirmDialog } from '../components/confirm-dialog';
import { AsyncBoundary, EmptyState } from '../components/feedback';
import { Icon } from '../components/icons';
import { PageHeader } from '../components/page-header';
import { useToast } from '../components/toast';
import { useI18n } from '../i18n';
import { withAbort } from '../resources';
import { SubscriptionEditor } from './subscription-editor';

type Editor = { subscription?: Subscription };

export const SubscriptionsPage = () => {
  const { t } = useI18n();
  const [editor, setEditor] = createSignal<Editor | null>(null, {
    name: 'subscription editor',
  });
  const subscriptions = createMemo(() => withAbort(list), {
    name: 'subscriptions',
  });
  const settings = createMemo(() => withAbort(getSettings), {
    name: 'subscription global settings',
  });
  const reload = () => {
    void refresh(subscriptions);
  };

  return (
    <section>
      <PageHeader
        title={t('nav.subscriptions')}
        action={
          <button
            class="btn btn-primary"
            type="button"
            onClick={() => setEditor({})}
          >
            <Icon name="plus" />
            {t('subscriptions.add')}
          </button>
        }
      />
      <AsyncBoundary>
        <SubscriptionList
          subscriptions={subscriptions()}
          defaultMaxItems={settings().default_max_items}
          onEdit={(subscription) => setEditor({ subscription })}
          onRemoved={reload}
        />
      </AsyncBoundary>
      <Show when={editor()} keyed>
        {(selection) => (
          <AsyncBoundary>
            <SubscriptionEditor
              subscription={selection.subscription}
              defaultMaxItems={settings().default_max_items}
              onClose={() => setEditor(null)}
              onSaved={reload}
            />
          </AsyncBoundary>
        )}
      </Show>
    </section>
  );
};

const SubscriptionList = (props: {
  subscriptions: Array<Subscription>;
  defaultMaxItems: number;
  onEdit: (subscription: Subscription) => void;
  onRemoved: () => void;
}) => {
  const { t } = useI18n();
  const [deleting, setDeleting] = createSignal<Subscription | null>(null, {
    name: 'subscription to delete',
  });

  return (
    <>
      <Show
        when={props.subscriptions.length}
        fallback={<EmptyState icon="rss" title={t('subscriptions.empty')} />}
      >
        <ul class="grid gap-3" aria-label={t('nav.subscriptions')}>
          <For each={props.subscriptions}>
            {(subscription) => (
              <SubscriptionRow
                subscription={subscription}
                defaultMaxItems={props.defaultMaxItems}
                onEdit={() => props.onEdit(subscription)}
                onDelete={() => setDeleting(subscription)}
              />
            )}
          </For>
        </ul>
      </Show>
      <Show when={deleting()} keyed>
        {(subscription) => (
          <DeleteSubscription
            subscription={subscription}
            onClose={() => setDeleting(null)}
            onRemoved={props.onRemoved}
          />
        )}
      </Show>
    </>
  );
};

const UsedBy = (props: { scripts: Subscription['used_by'] }) => {
  const { t } = useI18n();

  return (
    <Show
      when={props.scripts.length}
      fallback={
        <span class="text-base-content/60">{t('subscriptions.unused')}</span>
      }
    >
      <ul class="flex flex-wrap gap-1.5">
        <For each={props.scripts}>
          {(script) => (
            <li>
              <a
                class="badge badge-soft h-auto max-w-full wrap-anywhere hover:badge-primary"
                href={`/scripts/${encodeURIComponent(script.id)}`}
              >
                {script.name}
              </a>
            </li>
          )}
        </For>
      </ul>
    </Show>
  );
};

const MaxItems = (props: { value: number | null; global: number }) => {
  const { t } = useI18n();
  const unit = () => t('settings.unit.items');

  return (
    <Show
      when={props.value}
      fallback={
        <span class="text-base-content/60">
          {t('fields.globalValue', { value: props.global, unit: unit() })}
        </span>
      }
    >
      {(value) => `${value()} ${unit()}`}
    </Show>
  );
};

const SubscriptionRow = (props: {
  subscription: Subscription;
  defaultMaxItems: number;
  onEdit: () => void;
  onDelete: () => void;
}) => {
  const { t } = useI18n();

  return (
    <li class="rounded-box border border-base-300 bg-base-100 p-4">
      <div class="flex flex-wrap items-start justify-between gap-3">
        <div class="min-w-0 wrap-anywhere">
          <h2 class="font-semibold">{props.subscription.name}</h2>
          <p class="text-sm text-base-content/70">{props.subscription.url}</p>
        </div>
        <div class="flex flex-wrap gap-2">
          <button
            type="button"
            class="btn btn-sm"
            aria-label={t('subscriptions.editNamed', {
              name: props.subscription.name,
            })}
            onClick={() => props.onEdit()}
          >
            {t('subscriptions.edit')}
          </button>
          <button
            type="button"
            class="btn btn-error btn-outline btn-sm"
            aria-label={t('subscriptions.deleteNamed', {
              name: props.subscription.name,
            })}
            onClick={() => props.onDelete()}
          >
            {t('subscriptions.delete')}
          </button>
        </div>
      </div>
      <dl class="mt-3 grid gap-x-4 gap-y-2 border-t border-base-300 pt-3 text-sm sm:grid-cols-[max-content_minmax(0,1fr)]">
        <dt class="text-base-content/70">{t('subscriptions.maxItems')}</dt>
        <dd>
          <MaxItems
            value={props.subscription.max_items}
            global={props.defaultMaxItems}
          />
        </dd>
        <dt class="text-base-content/70">{t('subscriptions.usedBy')}</dt>
        <dd class="min-w-0">
          <UsedBy scripts={props.subscription.used_by} />
        </dd>
      </dl>
    </li>
  );
};

const DeleteSubscription = (props: {
  subscription: Subscription;
  onClose: () => void;
  onRemoved: () => void;
}) => {
  const { t } = useI18n();
  const toast = useToast();
  const [pending, setPending] = createSignal(false, {
    name: 'deleting subscription',
  });
  const [error, setError] = createSignal<unknown>(null, {
    name: 'delete subscription error',
  });
  const controller = new AbortController();
  onCleanup(() => controller.abort());
  const confirm = async () => {
    if (pending()) return;

    setPending(true);
    setError(null);
    try {
      await remove(props.subscription.id, controller.signal);
      if (controller.signal.aborted) return;

      props.onClose();
      toast.show(t('subscriptions.deleted'));
      props.onRemoved();
    } catch (failure) {
      if (!controller.signal.aborted) setError(failure);
    } finally {
      setPending(false);
    }
  };

  return (
    <ConfirmDialog
      open
      title={t('subscriptions.deleteNamed', { name: props.subscription.name })}
      message={t('subscriptions.deleteNote')}
      confirmLabel={t('subscriptions.delete')}
      pending={pending()}
      error={error()}
      onConfirm={() => void confirm()}
      onClose={props.onClose}
    >
      <div class="grid gap-1 text-sm">
        <p class="font-medium">{t('subscriptions.usedBy')}</p>
        <UsedBy scripts={props.subscription.used_by} />
      </div>
    </ConfirmDialog>
  );
};
