import { render } from '@solidjs/web';
import { screen } from '@testing-library/dom';
import userEvent from '@testing-library/user-event';
import { afterEach, expect } from 'vitest';
import { App } from '../src/app';

let disposeApp: (() => void) | undefined;

/** Renders the whole application at `path`, as the browser would load it. */
export const renderApp = (path: string) => {
  window.history.replaceState(null, '', path);
  const root = document.createElement('div');
  document.body.append(root);
  const user = userEvent.setup({ delay: null });
  disposeApp = render(() => <App />, root);

  return { user };
};

export const expectAbortOnFeedsNavigation = async (
  user: ReturnType<typeof renderApp>['user'],
  signal: AbortSignal | undefined
) => {
  expect(signal?.aborted).toBe(false);
  await user.click(screen.getByRole('link', { name: 'Feeds' }));
  expect(await screen.findByText('No feeds yet')).toBeVisible();
  expect(signal?.aborted).toBe(true);
};

export const cleanupApp = () => {
  disposeApp?.();
  disposeApp = undefined;
  document.body.innerHTML = '';
};

afterEach(cleanupApp);
