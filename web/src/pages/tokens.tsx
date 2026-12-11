import {
  createMemo,
  createSignal,
  For,
  onFlush,
  onSettled,
  Show,
} from 'solid-js';
import { getApiDocs, list, remove } from '../api/tokens';
import type { ApiToken } from '../api/types';
import { ConfirmDialog } from '../components/confirm-dialog';
import { DocsButton } from '../components/docs-dialog';
import { AsyncBoundary, EmptyState } from '../components/feedback';
import { Icon } from '../components/icons';
import { PageHeader } from '../components/page-header';
import { ClockProvider, RelativeTime, useNow } from '../components/time';
import { useToast } from '../components/toast';
import { useI18n } from '../i18n';
import { usePageSignal, withAbort } from '../resources';
import { TokenCreate } from './token-create';

type TokenAction = { kind: 'create' } | { kind: 'delete'; token: ApiToken };

type OpenAction = (action: TokenAction, trigger: HTMLButtonElement) => void;

const useTokenCatalog = () => {
  const [active, setActive] = createSignal<TokenAction | null>(null, {
    name: 'token dialog',
  });
  const [revision, setRevision] = createSignal(0, { name: 'token revision' });
  const tokens = createMemo(
    () => {
      revision();

      return withAbort(list);
    },
    { name: 'token list' }
  );
  let createButton: HTMLButtonElement | undefined;
  const open: OpenAction = (action, trigger) => {
    trigger.focus();
    setActive(action);
  };
  const close = () => setActive(null);
  const reload = () => {
    onFlush(close);
    setRevision((value) => value + 1);
    onSettled(() => {
      if (document.activeElement === document.body) createButton?.focus();
    });
  };
  const setCreateButton = (element: HTMLButtonElement) => {
    createButton = element;
  };

  return { active, tokens, open, close, reload, setCreateButton };
};

export const TokensPage = () => {
  const { t } = useI18n();
  const catalog = useTokenCatalog();

  return (
    <section class="grid min-w-0 gap-6">
      <PageHeader
        title={t('nav.tokens')}
        actions={
          <>
            <DocsButton
              label={t('tokens.docs')}
              closeLabel={t('app.dismiss')}
              copyLabel={t('tokens.copyDocs')}
              load={getApiDocs}
            />
            <CreateButton ref={catalog.setCreateButton} onOpen={catalog.open} />
          </>
        }
      />
      <AsyncBoundary>
        <TokenList tokens={catalog.tokens()} onOpen={catalog.open} />
      </AsyncBoundary>
      <Show when={catalog.active()} keyed>
        {(action) => (
          <TokenDialog
            action={action}
            onClose={catalog.close}
            onChanged={catalog.reload}
          />
        )}
      </Show>
    </section>
  );
};

const CreateButton = (props: {
  ref?: (element: HTMLButtonElement) => void;
  onOpen: OpenAction;
}) => {
  const { t } = useI18n();

  return (
    <button
      ref={props.ref}
      type="button"
      class="btn btn-primary"
      aria-haspopup="dialog"
      onClick={(event) => props.onOpen({ kind: 'create' }, event.currentTarget)}
    >
      <Icon name="plus" />
      {t('tokens.create')}
    </button>
  );
};

const TokenList = (props: { tokens: Array<ApiToken>; onOpen: OpenAction }) => {
  const { t } = useI18n();

  return (
    <Show
      when={props.tokens.length > 0}
      fallback={
        <div class="grid justify-items-center rounded-box border border-base-300 pb-6">
          <EmptyState title={t('tokens.empty')} />
          <CreateButton onOpen={props.onOpen} />
        </div>
      }
    >
      <ClockProvider>
        <ul class="grid divide-y divide-base-300 rounded-box border border-base-300 bg-base-100">
          <For each={props.tokens}>
            {(token) => <TokenRow token={token} onOpen={props.onOpen} />}
          </For>
        </ul>
      </ClockProvider>
    </Show>
  );
};

const TokenRow = (props: { token: ApiToken; onOpen: OpenAction }) => {
  const { t } = useI18n();
  const now = useNow();
  const expired = () => {
    const { expired, expires_at } = props.token;

    return expired || (expires_at !== null && expires_at <= now());
  };

  return (
    <li class="grid min-w-0 gap-3 p-4 sm:grid-cols-[minmax(0,1fr)_auto]">
      <div class="grid min-w-0 gap-2">
        <div class="flex flex-wrap items-center gap-x-3 gap-y-1">
          <h2 class="wrap-anywhere font-semibold">{props.token.name}</h2>
          <code class="text-base-content/70">••••{props.token.hint}</code>
          <Show when={expired()}>
            <span class="badge badge-warning badge-sm">
              {t('tokens.expired')}
            </span>
          </Show>
        </div>
        <TokenTimes token={props.token} />
      </div>
      <button
        type="button"
        class="btn btn-ghost btn-sm w-fit self-start text-error"
        aria-label={t('tokens.deleteNamed', { name: props.token.name })}
        aria-haspopup="dialog"
        onClick={(event) =>
          props.onOpen(
            { kind: 'delete', token: props.token },
            event.currentTarget
          )
        }
      >
        {t('tokens.delete')}
      </button>
    </li>
  );
};

const TokenTimes = (props: { token: ApiToken }) => {
  const { t } = useI18n();

  return (
    <dl class="flex flex-wrap gap-x-6 gap-y-2 text-sm">
      <div>
        <dt class="text-base-content/70">{t('tokens.createdAt')}</dt>
        <dd>
          <RelativeTime value={props.token.created_at} />
        </dd>
      </div>
      <div>
        <dt class="text-base-content/70">{t('tokens.expiry')}</dt>
        <dd>
          <Show
            when={props.token.expires_at !== null}
            fallback={t('tokens.neverExpires')}
          >
            <RelativeTime value={props.token.expires_at} />
          </Show>
        </dd>
      </div>
      <div>
        <dt class="text-base-content/70">{t('tokens.lastUsed')}</dt>
        <dd>
          <Show
            when={props.token.last_used_at !== null}
            fallback={t('tokens.neverUsed')}
          >
            <RelativeTime value={props.token.last_used_at} />
          </Show>
        </dd>
      </div>
    </dl>
  );
};

type DialogCallbacks = { onClose: () => void; onChanged: () => void };

const TokenDialog = (props: DialogCallbacks & { action: TokenAction }) => (
  <Show
    when={props.action.kind === 'delete' && props.action.token}
    fallback={
      <TokenCreate onClose={props.onClose} onCreated={props.onChanged} />
    }
  >
    {(token) => (
      <DeleteToken
        token={token()}
        onClose={props.onClose}
        onChanged={props.onChanged}
      />
    )}
  </Show>
);

const useDeleteToken = (props: { token: ApiToken; onChanged: () => void }) => {
  const { t } = useI18n();
  const { show } = useToast();
  const signal = usePageSignal();
  const [pending, setPending] = createSignal(false, { name: 'deleting token' });
  const [error, setError] = createSignal<unknown>(null, {
    name: 'delete token error',
  });
  const confirm = async () => {
    if (pending()) return;

    setPending(true);
    setError(null);
    try {
      await remove(props.token.id, signal);
      signal.throwIfAborted();
      show(() => t('tokens.deleted'));
      props.onChanged();
    } catch (failure) {
      if (!signal.aborted) setError(failure);
    } finally {
      if (!signal.aborted) setPending(false);
    }
  };

  return { pending, error, confirm };
};

const DeleteToken = (props: DialogCallbacks & { token: ApiToken }) => {
  const { t } = useI18n();
  const deletion = useDeleteToken(props);

  return (
    <ConfirmDialog
      open
      title={t('tokens.deleteTitle', { name: props.token.name })}
      message={t('tokens.deleteNote')}
      confirmLabel={t('tokens.delete')}
      pending={deletion.pending()}
      error={deletion.error()}
      onConfirm={() => void deletion.confirm()}
      onClose={props.onClose}
    />
  );
};
