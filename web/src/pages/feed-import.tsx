import { createEffect, createMemo, createSignal, For, Show } from 'solid-js';
import { create } from '../api/feeds';
import type { Feed } from '../api/types';
import { ModalDialog } from '../components/confirm-dialog';
import { useI18n } from '../i18n';
import { usePageSignal } from '../resources';
import { type OpmlEntry, parseOpml } from './opml';

type ImportProps = {
  feeds: Array<Feed>;
  /** `imported` is true once any feed was saved in this dialog. */
  onClose: (imported: boolean) => void;
};

type Result = { status: 'imported' } | { status: 'failed'; error: unknown };

const previewRows = (entries: Array<OpmlEntry>, feeds: Array<Feed>) => {
  const existing = new Set(feeds.map((feed) => feed.url));
  const seen = new Set<string>();

  return entries.map((entry) => {
    let reason: 'exists' | 'duplicate' | undefined;
    if (seen.has(entry.url)) reason = 'duplicate';
    else if (existing.has(entry.url)) reason = 'exists';
    seen.add(entry.url);
    const [checked, setChecked] = createSignal(!reason, {
      name: 'include feed',
    });
    const [result, setResult] = createSignal<Result | null>(null, {
      name: 'feed result',
    });

    return { entry, reason, checked, setChecked, result, setResult };
  });
};

type Row = ReturnType<typeof previewRows>[number];

const importOne = async (
  entry: OpmlEntry,
  signal: AbortSignal
): Promise<Result> => {
  try {
    await create({ ...entry, max_items: null }, signal);
    return { status: 'imported' };
  } catch (error) {
    return { status: 'failed', error };
  }
};

const runImport = async (
  selected: Array<Row>,
  signal: AbortSignal,
  report: (result: Result) => void
) => {
  const queue = selected.values();
  const worker = async () => {
    for (const row of queue) {
      if (signal.aborted) return;
      const result = await importOne(row.entry, signal);
      if (signal.aborted) return;
      row.setResult(result);
      report(result);
    }
  };

  await Promise.all(
    Array.from({ length: Math.min(4, selected.length) }, worker)
  );
};

const usePreview = (
  props: ImportProps,
  signal: AbortSignal,
  reset: () => void
) => {
  const [rows, setRows] = createSignal<Array<Row>>([], {
    name: 'OPML preview',
  });
  const [error, setError] = createSignal<
    'empty' | 'invalid' | 'unreadable' | null
  >(null, { name: 'OPML file error' });
  let revision = 0;
  const choose = async (file?: File) => {
    const current = ++revision;
    setRows([]);
    reset();
    setError(null);
    if (!file) return;
    const text = await file.text().catch(() => null);
    if (signal.aborted || current !== revision) return;
    if (text === null) return setError('unreadable');
    const parsed = parseOpml(text);
    if ('error' in parsed) setError(parsed.error);
    else setRows(previewRows(parsed.entries, props.feeds));
  };
  return { rows, error, choose };
};

const useImport = (props: ImportProps) => {
  const signal = usePageSignal();
  const [progress, setProgress] = createSignal<{
    done: number;
    failed: number;
    total: number;
  } | null>(null, { name: 'import progress' });
  const preview = usePreview(props, signal, () => setProgress(null));
  const selectable = createMemo(
    () => preview.rows().filter((row) => !row.reason),
    {
      name: 'available feeds',
    }
  );
  const selected = createMemo(
    () => selectable().filter((row) => row.checked()),
    { name: 'selected feeds' }
  );
  let imported = false;
  const start = async () => {
    const batch = selected();
    if (progress() || !batch.length || signal.aborted) return;
    const total = batch.length;
    let done = 0;
    let failed = 0;
    setProgress({ done, failed, total });
    await runImport(batch, signal, (result) => {
      done++;
      if (result.status === 'failed') failed++;
      else imported = true;
      setProgress({ done, failed, total });
    });
  };
  const close = () => props.onClose(imported);

  return { ...preview, progress, selectable, selected, start, close };
};

type ImportState = ReturnType<typeof useImport>;

export const FeedImport = (props: ImportProps) => {
  const { t } = useI18n();
  const state = useImport(props);
  const pending = () => state.progress()?.done !== state.progress()?.total;

  return (
    <ModalDialog
      open
      title={t('feeds.import')}
      pending={pending()}
      onClose={state.close}
    >
      <FilePicker state={state} pending={pending()} />
      <Show when={state.rows().length}>
        <div class="grid min-w-0 divide-y divide-base-300 rounded-box border border-base-300">
          <SelectAll state={state} />
          <ul class="max-h-[42dvh] min-w-0 divide-y divide-base-300 overflow-y-auto">
            <For each={state.rows()}>
              {(row) => <PreviewRow row={row} locked={!!state.progress()} />}
            </For>
          </ul>
        </div>
      </Show>
      <ImportFooter state={state} pending={pending()} />
    </ModalDialog>
  );
};

const FilePicker = (props: { state: ImportState; pending: boolean }) => {
  const { t } = useI18n();

  return (
    <label class="grid min-w-0 gap-2">
      {t('feeds.import.file')}
      <input
        class="file-input w-full min-w-0 not-focus-visible:outline-none file:m-0 file:me-3 file:h-full file:border-0 file:border-e file:border-base-300"
        type="file"
        accept=".opml,.xml,text/xml,application/xml"
        disabled={props.pending}
        aria-invalid={props.state.error() ? 'true' : undefined}
        aria-label={t('feeds.import.file')}
        onChange={(event) =>
          void props.state.choose(event.currentTarget.files?.[0])
        }
      />
      <Show when={props.state.error()}>
        {(error) => (
          <span role="alert" class="text-sm text-error">
            {t(`feeds.import.${error()}`)}
          </span>
        )}
      </Show>
    </label>
  );
};

const SelectAll = (props: { state: ImportState }) => {
  const { t } = useI18n();
  const count = () => props.state.selected().length;
  const total = () => props.state.selectable().length;
  let input: HTMLInputElement | undefined;
  createEffect(
    () => count() > 0 && count() < total(),
    (mixed) => {
      if (input) input.indeterminate = mixed;
    },
    { name: 'partial feed selection' }
  );

  return (
    <label class="flex items-center gap-3 p-3">
      <input
        ref={input}
        type="checkbox"
        class="checkbox"
        disabled={!total() || !!props.state.progress()}
        checked={total() > 0 && count() === total()}
        onChange={(event) => {
          for (const row of props.state.selectable())
            row.setChecked(event.currentTarget.checked);
        }}
      />
      {t('feeds.import.all')}
    </label>
  );
};

const PreviewRow = (props: { row: Row; locked: boolean }) => {
  const { t } = useI18n();
  const entry = props.row.entry;
  const status = () => props.row.reason ?? props.row.result()?.status;
  return (
    <li class="grid min-w-0 gap-1 p-3">
      <label class="flex min-w-0 items-start gap-3">
        <input
          type="checkbox"
          class="checkbox"
          aria-label={entry.name ?? entry.url}
          disabled={props.locked || !!props.row.reason}
          checked={props.row.checked()}
          onChange={(event) =>
            props.row.setChecked(event.currentTarget.checked)
          }
        />
        <span class="grid min-w-0 flex-1 wrap-anywhere">
          {entry.name ?? t('feeds.import.upstream')}
          <span class="font-mono text-xs text-base-content/70">
            {entry.url}
          </span>
        </span>
        <Show when={status()}>
          {(value) => (
            <span class="badge badge-ghost badge-sm">
              {t(`feeds.import.${value()}`)}
            </span>
          )}
        </Show>
      </label>
      <RowError row={props.row} />
    </li>
  );
};

const RowError = (props: { row: Row }) => {
  const { translateError } = useI18n();
  const failure = () => {
    const result = props.row.result();
    return result?.status === 'failed' && result;
  };

  return (
    <Show when={failure()}>
      {(result) => (
        <p class="wrap-anywhere text-sm text-error">
          {translateError(result().error)}
        </p>
      )}
    </Show>
  );
};

const ImportFooter = (props: { state: ImportState; pending: boolean }) => {
  const { t } = useI18n();
  const count = () => props.state.selected().length;
  const status = () => {
    const progress = props.state.progress();
    if (!progress) return '';
    const { done, total, failed } = progress;
    return props.pending
      ? t('feeds.import.progress', { done, total })
      : t('feeds.import.summary', { ok: done - failed, failed });
  };

  return (
    <div class="flex flex-wrap items-center justify-end gap-2">
      <p role="status" class="me-auto text-sm tabular-nums">
        {status()}
      </p>
      <button
        type="button"
        class="btn btn-ghost"
        disabled={props.pending}
        onClick={props.state.close}
      >
        {t('feeds.import.close')}
      </button>
      <button
        type="button"
        class="btn btn-primary"
        disabled={!count() || !!props.state.progress()}
        onClick={() => void props.state.start()}
      >
        {t('feeds.import.submit', { n: count() })}
      </button>
    </div>
  );
};
