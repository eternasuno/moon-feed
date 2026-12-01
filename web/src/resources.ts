import { createMemo, onCleanup } from 'solid-js';
import { getSettings } from './api/client';

export const withAbort = <T>(load: (signal: AbortSignal) => Promise<T>) => {
  const controller = new AbortController();
  onCleanup(() => controller.abort());

  return load(controller.signal);
};

export const useSettings = () =>
  createMemo(() => withAbort(getSettings), { name: 'settings' });
