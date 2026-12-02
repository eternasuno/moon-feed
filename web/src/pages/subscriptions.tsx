import {
  createMemo,
  createSignal,
  For,
  onCleanup,
  refresh,
  Show,
} from 'solid-js';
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
          onEdit={(subscription) => setEditor({ subscription })}
          onRemoved={reload}
        />
      </AsyncBoundary>
      <Show when={editor()} keyed>
        {(selection) => (
          <SubscriptionEditor
            subscription={selection.subscription}
            onClose={() => setEditor(null)}
            onSaved={reload}
          />
        )}
      </Show>
    </section>
  );
};

const SubscriptionList = (props: {
  subscriptions: Array<Subscription>;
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
    <Show when={props.scripts.length} fallback={t('subscriptions.unused')}>
      <ul class="list-disc space-y-1 ps-5 wrap-anywhere">
        <For each={props.scripts}>{(script) => <li>{script.name}</li>}</For>
      </ul>
    </Show>
  );
};

const SubscriptionRow = (props: {
  subscription: Subscription;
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
      <dl class="mt-3 flex flex-wrap gap-x-8 gap-y-2 text-sm">
        <div>
          <dt class="text-base-content/70">{t('subscriptions.maxItems')}</dt>
          <dd>{props.subscription.max_items}</dd>
        </div>
        <div>
          <dt class="text-base-content/70">{t('subscriptions.usedBy')}</dt>
          <dd>
            <UsedBy scripts={props.subscription.used_by} />
          </dd>
        </div>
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
