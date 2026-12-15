import { createMemo, createSignal, onFlush, onSettled } from 'solid-js';
import { usePageSignal, withAbort } from '../resources';
import { Icon } from './icons';

export const useCatalog = <Action, Item>(
  load: (signal: AbortSignal) => Promise<Array<Item>>
) => {
  const [active, setActive] = createSignal<Action | null>(null, {
    name: 'catalog dialog',
  });
  const [revision, setRevision] = createSignal(0, { name: 'catalog revision' });
  const items = createMemo(
    () => {
      revision();

      return withAbort(load);
    },
    { name: 'catalog list' }
  );
  let createButton: HTMLButtonElement | undefined;
  const open = (action: Action, trigger: HTMLButtonElement) => {
    trigger.focus();
    setActive(() => action);
  };
  const close = () => setActive(null);
  const reload = (fallback?: HTMLElement) => {
    onFlush(close);
    setRevision((value) => value + 1);
    onSettled(() => {
      if (document.activeElement === document.body)
        (fallback ?? createButton)?.focus();
    });
  };
  const setCreateButton = (element: HTMLButtonElement) => {
    createButton = element;
  };

  return { active, items, open, close, reload, setCreateButton };
};

export const useConfirmedDelete = <T,>(
  remove: (signal: AbortSignal) => Promise<T>,
  onSuccess: (result: T) => void
) => {
  const signal = usePageSignal();
  const [pending, setPending] = createSignal(false, { name: 'deleting' });
  const [error, setError] = createSignal<unknown>(null, {
    name: 'delete error',
  });
  const confirm = async () => {
    if (pending()) return;

    setPending(true);
    setError(null);
    try {
      const result = await remove(signal);
      signal.throwIfAborted();
      onSuccess(result);
    } catch (failure) {
      if (!signal.aborted) setError(failure);
    } finally {
      if (!signal.aborted) setPending(false);
    }
  };

  return { pending, error, clearError: () => setError(null), confirm };
};

export const CreateButton = (props: {
  secondary?: boolean;
  label: string;
  ref?: (element: HTMLButtonElement) => void;
  onOpen: (opener: HTMLButtonElement) => void;
}) => (
  <button
    ref={props.ref}
    type="button"
    aria-haspopup="dialog"
    class={props.secondary ? 'btn btn-link mt-2' : 'btn btn-primary'}
    onClick={(event) => props.onOpen(event.currentTarget)}
  >
    <Icon name="plus" />
    {props.label}
  </button>
);
