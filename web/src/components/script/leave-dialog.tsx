import { useBeforeLeave } from '@solidjs/router';
import { createEffect, createSignal, onCleanup } from 'solid-js';
import { isRedirectingToLogin } from '../../api/client';
import { useI18n } from '../../i18n';
import { ConfirmDialog } from '../confirm-dialog';
import { registerLeaveGuard } from '../leave-guard';
import type { Workspace } from './use-workspace';

const useBeforeUnload = (guarded: () => boolean) => {
  const prevent = (event: BeforeUnloadEvent) => {
    if (guarded() && !isRedirectingToLogin()) event.preventDefault();
  };
  createEffect(
    guarded,
    (active) => {
      if (!active) return;
      window.addEventListener('beforeunload', prevent);
      return () => window.removeEventListener('beforeunload', prevent);
    },
    { name: 'protect script edits on unload' }
  );
};

const usePrompt = (workspace: Workspace) => {
  const [open, setOpen] = createSignal(false, { name: 'leave prompt' });
  let pending: ((leave: boolean) => void) | undefined;
  const finish = (leave: boolean) => {
    const resolve = pending;
    pending = undefined;
    setOpen(false);
    resolve?.(leave);
  };
  const request = (resolve: (leave: boolean) => void) => {
    if (pending) return resolve(false);
    pending = resolve;
    if (!workspace.mutation.saving()) setOpen(true);
  };

  createEffect(
    workspace.mutation.saving,
    (saving) => {
      if (saving || !pending) return;
      if (workspace.dirty()) setOpen(true);
      else finish(true);
    },
    { name: 'resume navigation after save' }
  );
  onCleanup(() => pending?.(false));

  return { open, request, finish };
};

export const useLeaveGuard = (workspace: Workspace) => {
  const prompt = usePrompt(workspace);
  let allowed = false;
  const guarded = () => !allowed && workspace.dirty();
  const discard = () => {
    workspace.editor.editor()?.clearDraft();
    allowed = true;
  };

  useBeforeUnload(guarded);
  useBeforeLeave((event) => {
    if (!guarded()) return;
    event.preventDefault();
    prompt.request((leave) => {
      if (leave) event.retry(true);
    });
  });
  onCleanup(
    registerLeaveGuard(() =>
      guarded() ? new Promise<boolean>(prompt.request) : Promise.resolve(true)
    )
  );

  return { ...prompt, discard };
};

export const LeaveDialog = (props: {
  guard: ReturnType<typeof useLeaveGuard>;
}) => {
  const { t } = useI18n();

  return (
    <ConfirmDialog
      open={props.guard.open()}
      title={t('script.leaveTitle')}
      message={t('script.leaveMessage')}
      confirmLabel={t('script.leave')}
      cancelLabel={t('script.stay')}
      onClose={() => props.guard.finish(false)}
      onConfirm={() => {
        props.guard.discard();
        props.guard.finish(true);
      }}
    />
  );
};
