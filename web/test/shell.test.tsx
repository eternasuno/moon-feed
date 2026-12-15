import { screen, waitFor, within } from '@testing-library/dom';
import { expect, test, vi } from 'vitest';
import { ApiError, getSession, login, logout } from '../src/api/client';
import { get } from '../src/api/scripts';
import { deferred, makeScriptDetail } from './fixtures';
import { cleanupApp, renderApp } from './render';

const mainNavigation = () =>
  screen.findByRole('navigation', { name: 'Main navigation' });

const welcomeHeading = () =>
  screen.findByRole('heading', { name: 'Welcome back' });

// happy-dom exposes the popover attribute without the native open/close API.
const testPopover = (trigger: HTMLElement) => {
  const id = trigger.getAttribute('popovertarget');
  const menu = id && document.getElementById(id);
  if (!(menu instanceof HTMLElement))
    throw new Error('Missing preference menu');

  menu.hidden = true;
  Object.defineProperties(menu, {
    showPopover: {
      value: () => {
        menu.hidden = false;
        const event = new Event('toggle');
        Object.defineProperty(event, 'newState', { value: 'open' });
        menu.dispatchEvent(event);
      },
    },
    hidePopover: {
      value: () => {
        menu.hidden = true;
      },
    },
  });

  return within(menu);
};

test.each([
  [
    'an unauthenticated session',
    () => vi.mocked(getSession).mockResolvedValue({ authenticated: false }),
  ],
  [
    'a 401 from the session endpoint',
    () =>
      vi
        .mocked(getSession)
        .mockRejectedValue(new ApiError('unauthorized', 'No session', 401)),
  ],
] as const)('redirects to login for %s', async (_reason, mockSession) => {
  mockSession();
  renderApp('/');

  expect(await welcomeHeading()).toBeVisible();
  expect(window.location.pathname).toBe('/login');
  expect(getSession).toHaveBeenCalledExactlyOnceWith(expect.any(AbortSignal));
});

test('shows a login error and re-enables the password', async () => {
  const response = deferred<void>();
  vi.mocked(login).mockReturnValue(response.promise);
  const { user } = renderApp('/login');
  await welcomeHeading();

  const password = screen.getByLabelText('Password');
  await user.type(password, 'wrong-password');
  await user.click(screen.getByRole('button', { name: 'Sign in' }));
  await waitFor(() => expect(password).toBeDisabled());
  response.reject(new ApiError('unauthorized', 'Incorrect password', 401));

  expect(await screen.findByRole('alert')).toHaveTextContent(
    'Authentication failed. Check your password or sign in again.'
  );
  expect(password).toBeEnabled();
  expect(window.location.pathname).toBe('/login');
  expect(login).toHaveBeenCalledTimes(1);
});

test('submits the password and opens the home page after login', async () => {
  const { user } = renderApp('/login');
  await welcomeHeading();

  await user.type(screen.getByLabelText('Password'), 'example-password');
  await user.click(screen.getByRole('button', { name: 'Sign in' }));

  expect(await screen.findByText('No scripts yet')).toBeVisible();
  expect(window.location.pathname).toBe('/');
  expect(login).toHaveBeenCalledExactlyOnceWith(
    'example-password',
    expect.any(AbortSignal)
  );
  expect(getSession).toHaveBeenCalledExactlyOnceWith(expect.any(AbortSignal));
});

test('logs out and returns to login', async () => {
  const { user } = renderApp('/');

  await user.click(await screen.findByRole('button', { name: 'Log out' }));

  expect(await welcomeHeading()).toBeVisible();
  expect(window.location.pathname).toBe('/login');
  expect(logout).toHaveBeenCalledExactlyOnceWith(expect.any(AbortSignal));
});

test('shows a logout error and stays on the home page', async () => {
  vi.mocked(logout).mockRejectedValue(
    new ApiError('internal', 'Logout failed', 500)
  );
  const { user } = renderApp('/');

  await user.click(await screen.findByRole('button', { name: 'Log out' }));

  const notifications = screen.getByRole('region', { name: 'Notifications' });
  expect(notifications).toHaveAttribute('aria-live', 'polite');
  expect(
    await within(notifications).findByText('A server error occurred.')
  ).toBeVisible();
  expect(window.location.pathname).toBe('/');
  expect(screen.getByText('No scripts yet')).toBeVisible();
  expect(logout).toHaveBeenCalledExactlyOnceWith(expect.any(AbortSignal));
});

test('switches to Chinese and restores it on a fresh render', async () => {
  const { user } = renderApp('/');
  const nav = await mainNavigation();
  expect(within(nav).getByRole('link', { name: 'Home' })).toBeVisible();

  const language = screen.getByRole('button', { name: /^Language/ });
  const options = testPopover(language);
  language.focus();
  await user.keyboard('{ArrowDown}');
  expect(
    options.getByRole('menuitemradio', { name: 'English', checked: true })
  ).toBeVisible();
  await user.click(options.getByRole('menuitemradio', { name: '简体中文' }));
  expect(language).toHaveFocus();

  expect(await within(nav).findByRole('link', { name: '首页' })).toBeVisible();
  expect(document.documentElement).toHaveAttribute('lang', 'zh');
  expect(localStorage.getItem('moonfeed.locale')).toBe('zh');

  cleanupApp();
  document.documentElement.lang = 'en';
  renderApp('/');

  expect(await screen.findByRole('link', { name: '首页' })).toBeVisible();
  expect(document.documentElement).toHaveAttribute('lang', 'zh');
});

test('stores dark theme and clears it for System', async () => {
  const { user } = renderApp('/');
  const trigger = await screen.findByRole('button', { name: /^Appearance/ });
  const options = testPopover(trigger);
  trigger.focus();
  await user.keyboard('{ArrowDown}');
  await user.click(options.getByRole('menuitemradio', { name: 'Dark' }));

  expect(document.documentElement).toHaveAttribute('data-theme', 'night');
  expect(localStorage.getItem('moonfeed.theme')).toBe('dark');
  await user.keyboard('{ArrowDown}');
  expect(
    options.getByRole('menuitemradio', { name: 'Dark', checked: true })
  ).toBeVisible();
  await user.click(options.getByRole('menuitemradio', { name: 'System' }));

  expect(document.documentElement).not.toHaveAttribute('data-theme');
  expect(localStorage.getItem('moonfeed.theme')).toBe('system');
  await user.keyboard('{ArrowDown}');
  expect(
    options.getByRole('menuitemradio', { name: 'System', checked: true })
  ).toBeVisible();
  expect(
    options.getByRole('menuitemradio', { name: 'Dark', checked: false })
  ).toBeVisible();
});

test('applies the stored light theme at startup', async () => {
  localStorage.setItem('moonfeed.theme', 'light');
  const { user } = renderApp('/');
  const trigger = await screen.findByRole('button', { name: /^Appearance/ });
  const options = testPopover(trigger);
  trigger.focus();
  await user.keyboard('{ArrowDown}');
  expect(
    options.getByRole('menuitemradio', { name: 'Light', checked: true })
  ).toBeVisible();
  expect(document.documentElement).toHaveAttribute('data-theme', 'winter');
});

test('navigates across the three sidebar destinations', async () => {
  const { user } = renderApp('/');
  const nav = within(await mainNavigation());
  const home = nav.getByRole('link', { name: 'Home' });
  const feeds = nav.getByRole('link', { name: 'Feeds' });
  const settings = nav.getByRole('link', { name: 'Settings' });
  expect(home).toHaveAttribute('aria-current', 'page');

  await user.click(feeds);
  expect(await screen.findByRole('heading', { name: 'Feeds' })).toBeVisible();
  expect(feeds).toHaveAttribute('aria-current', 'page');
  expect(home).not.toHaveAttribute('aria-current');

  await user.click(settings);
  expect(
    await screen.findByRole('heading', { name: 'Settings' })
  ).toBeVisible();
  expect(settings).toHaveAttribute('aria-current', 'page');
  expect(feeds).not.toHaveAttribute('aria-current');

  await user.click(home);
  expect(await screen.findByRole('heading', { name: 'Home' })).toBeVisible();
  expect(home).toHaveAttribute('aria-current', 'page');
});

test('shows a load error for an unknown script ID without redirecting', async () => {
  vi.mocked(get).mockRejectedValue(new ApiError('not_found', 'Missing', 404));
  renderApp('/scripts/new');

  expect(await screen.findByRole('alert')).toHaveTextContent(
    'The requested resource was not found.'
  );
  expect(get).toHaveBeenCalledExactlyOnceWith('new', expect.any(AbortSignal));
  expect(screen.getByRole('button', { name: 'Retry' })).toBeVisible();
  expect(window.location.pathname).toBe('/scripts/new');
});

test('opens the saved script workspace', async () => {
  const path = '/scripts/script-1';
  vi.mocked(get).mockResolvedValue(makeScriptDetail());
  renderApp(path);

  expect(
    await screen.findByRole('textbox', { name: 'Script name' })
  ).toHaveValue('Daily headlines');
  expect(window.location.pathname).toBe(path);
  expect(
    within(await mainNavigation()).getByRole('link', { name: 'Home' })
  ).toHaveAttribute('aria-current', 'page');
});

test('keeps navigation and preference controls available in the icon rail', async () => {
  const { user } = renderApp('/');
  const collapse = await screen.findByRole('button', {
    name: 'Collapse sidebar',
  });
  expect(collapse).toHaveAttribute('aria-expanded', 'true');
  await user.click(collapse);

  const expand = screen.getByRole('button', { name: 'Expand sidebar' });
  expect(expand).toHaveAttribute('aria-expanded', 'false');
  const nav = within(await mainNavigation());
  expect(
    nav.getByRole('link', { name: 'Home', current: 'page' })
  ).toBeVisible();
  expect(nav.getByRole('link', { name: 'Feeds' })).toBeVisible();
  expect(nav.getByRole('link', { name: 'Settings' })).toBeVisible();
  expect(screen.getByRole('button', { name: 'Language' })).toBeVisible();
  expect(screen.getByRole('button', { name: 'Appearance' })).toBeVisible();
  expect(screen.getByRole('button', { name: 'Log out' })).toBeVisible();

  await user.click(expand);
  expect(
    screen.getByRole('button', { name: 'Collapse sidebar' })
  ).toHaveAttribute('aria-expanded', 'true');
});

test('redirects an unknown path to the home page', async () => {
  renderApp('/nope');

  expect(await screen.findByText('No scripts yet')).toBeVisible();
  expect(window.location.pathname).toBe('/');
});

test('opens the mobile menu and closes it on navigation', async () => {
  const { user } = renderApp('/');
  const opener = await screen.findByRole('button', { name: 'Open menu' });
  expect(opener).toHaveAttribute('aria-expanded', 'false');

  await user.click(opener);

  const menu = await screen.findByRole('dialog', { name: 'Main navigation' });
  expect(menu).toHaveAttribute('open');
  expect(opener).toHaveAttribute('aria-expanded', 'true');
  await user.click(within(menu).getByRole('link', { name: 'Settings' }));

  await waitFor(() => expect(window.location.pathname).toBe('/settings'));
  expect(menu).not.toHaveAttribute('open');
  expect(opener).toHaveAttribute('aria-expanded', 'false');
});
