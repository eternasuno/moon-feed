import { For, Show } from 'solid-js';
import { getApiDocs, list, remove } from '../api/tokens';
import type { ApiToken } from '../api/types';
import {
  CreateButton,
  useCatalog,
  useConfirmedDelete,
} from '../components/catalog';
import { ConfirmDialog } from '../components/confirm-dialog';
import { DocsButton } from '../components/docs-dialog';
import { AsyncBoundary, EmptyState } from '../components/feedback';
import { Icon } from '../components/icons';
import { PageHeader } from '../components/page-header';
import { RelativeTime, useNow } from '../components/time';
import { useToast } from '../components/toast';
import { useI18n } from '../i18n';
import { TokenCreate } from './token-create';

type TokenAction = { kind: 'create' } | { kind: 'delete'; token: ApiToken };

type OpenAction = (action: TokenAction, trigger: HTMLButtonElement) => void;

export const TokensPage = () => {
  const { t } = useI18n();
  const catalog = useCatalog<TokenAction, ApiToken>(list);

  return (
    <section class="@container grid min-w-0 gap-6">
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
            <CreateButton
              label={t('tokens.create')}
              ref={catalog.setCreateButton}
              onOpen={(opener) => catalog.open({ kind: 'create' }, opener)}
            />
          </>
        }
      />
      <AsyncBoundary>
        <TokenList tokens={catalog.items()} onOpen={catalog.open} />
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

const TokenList = (props: { tokens: Array<ApiToken>; onOpen: OpenAction }) => {
  const { t } = useI18n();

  return (
    <Show
      when={props.tokens.length > 0}
      fallback={
        <section
          aria-label={t('tokens.empty')}
          class="grid justify-items-center rounded-box border border-base-300 bg-base-100 pb-6"
        >
          <EmptyState title={t('tokens.empty')} hint={t('tokens.emptyHint')} />
          <CreateButton
            secondary
            label={t('tokens.create')}
            onOpen={(opener) => props.onOpen({ kind: 'create' }, opener)}
          />
        </section>
      }
    >
      <ul class="min-w-0 divide-y divide-base-300 overflow-hidden rounded-box border border-base-300 bg-base-100">
        <For each={props.tokens}>
          {(token) => <TokenRow token={token} onOpen={props.onOpen} />}
        </For>
      </ul>
    </Show>
  );
};

const TokenRow = (props: { token: ApiToken; onOpen: OpenAction }) => {
  const { t } = useI18n();
  const now = useNow();
  const deleteLabel = () => t('tokens.deleteNamed', { name: props.token.name });
  const expired = () => {
    const { expired, expires_at } = props.token;

    return expired || (expires_at !== null && expires_at <= now());
  };

  return (
    <li class="grid min-w-0 grid-cols-[minmax(0,1fr)_auto] gap-x-5 gap-y-2 px-4 py-4 sm:px-5 @3xl:grid-cols-[minmax(0,1fr)_8rem_8rem_8rem_auto] @3xl:items-center">
      <div class="grid min-w-0 gap-1">
        <h2 class="wrap-anywhere font-semibold">{props.token.name}</h2>
        <div class="flex flex-wrap items-center gap-x-3 gap-y-1 text-sm">
          <code class="text-base-content/70">••••{props.token.hint}</code>
          <Show when={expired()}>
            <span class="text-warning">{t('tokens.expired')}</span>
          </Show>
        </div>
      </div>
      <TokenTimes token={props.token} />
      <button
        type="button"
        class="btn btn-ghost btn-sm btn-square col-start-2 row-start-1 self-start @3xl:col-start-5 @3xl:self-center hover:bg-error/10 hover:text-error"
        aria-label={deleteLabel()}
        title={deleteLabel()}
        aria-haspopup="dialog"
        onClick={(event) =>
          props.onOpen(
            { kind: 'delete', token: props.token },
            event.currentTarget
          )
        }
      >
        <Icon name="trash" />
      </button>
    </li>
  );
};

const TokenTimes = (props: { token: ApiToken }) => {
  const { t } = useI18n();

  return (
    <dl class="contents text-sm tabular-nums">
      <div class="col-span-full flex flex-wrap gap-x-2 @3xl:col-auto @3xl:flex-col">
        <dt class="text-base-content/70 @3xl:text-xs">
          {t('tokens.createdAt')}
        </dt>
        <dd>
          <RelativeTime value={props.token.created_at} />
        </dd>
      </div>
      <div class="col-span-full flex flex-wrap gap-x-2 @3xl:col-auto @3xl:flex-col">
        <dt class="text-base-content/70 @3xl:text-xs">{t('tokens.expiry')}</dt>
        <dd>
          <Show
            when={props.token.expires_at !== null}
            fallback={t('tokens.neverExpires')}
          >
            <RelativeTime value={props.token.expires_at} />
          </Show>
        </dd>
      </div>
      <div class="col-span-full flex flex-wrap gap-x-2 @3xl:col-auto @3xl:flex-col">
        <dt class="text-base-content/70 @3xl:text-xs">
          {t('tokens.lastUsed')}
        </dt>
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

const DeleteToken = (props: DialogCallbacks & { token: ApiToken }) => {
  const { t } = useI18n();
  const { show } = useToast();
  const deletion = useConfirmedDelete(
    (signal) => remove(props.token.id, signal),
    () => {
      show(() => t('tokens.deleted'));
      props.onChanged();
    }
  );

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
