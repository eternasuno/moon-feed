import { createMemo, onCleanup } from 'solid-js';
import { getSettings } from './api/client';

export const usePageSignal = (): AbortSignal => {
  const controller = new AbortController();
  onCleanup(() => controller.abort());

  return controller.signal;
};

export const withAbort = async <T>(
  load: (signal: AbortSignal) => Promise<T>
): Promise<T> => {
  const signal = usePageSignal();
  const data = await load(signal);
  signal.throwIfAborted();

  return data;
};

export const useSettings = () =>
  createMemo(() => withAbort(getSettings), { name: 'settings' });
