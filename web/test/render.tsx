import { render } from '@solidjs/web';
import userEvent from '@testing-library/user-event';
import { afterEach } from 'vitest';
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

export const cleanupApp = () => {
  disposeApp?.();
  disposeApp = undefined;
  document.body.innerHTML = '';
};

afterEach(cleanupApp);
