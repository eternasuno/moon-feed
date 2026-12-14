import type { JSX } from '@solidjs/web';
import { createSignal } from 'solid-js';
import { usePageSignal } from '../resources';

export const useSubmission = <Input, Result>(
  readInput: (data: FormData) => Input,
  save: (input: Input, signal: AbortSignal) => Promise<Result>,
  onSuccess: (result: Result) => void
) => {
  const signal = usePageSignal();
  const [pending, setPending] = createSignal(false, { name: 'submitting' });
  const [error, setError] = createSignal<unknown>(null, {
    name: 'submission error',
  });
  const clearError = () => setError(null);
  const submit: JSX.EventHandler<HTMLFormElement, SubmitEvent> = async (
    event
  ) => {
    event.preventDefault();
    if (pending()) return;

    const input = readInput(new FormData(event.currentTarget));
    setPending(true);
    clearError();
    try {
      const result = await save(input, signal);
      signal.throwIfAborted();
      onSuccess(result);
    } catch (failure) {
      if (!signal.aborted) setError(failure);
    } finally {
      if (!signal.aborted) setPending(false);
    }
  };

  return { pending, error, submit, clearError };
};
