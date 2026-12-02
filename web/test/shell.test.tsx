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
  expect(login).toHaveBeenCalledExactlyOnceWith('example-password');
  expect(getSession).toHaveBeenCalledExactlyOnceWith(expect.any(AbortSignal));
});

test('logs out and returns to login', async () => {
  const { user } = renderApp('/');

  await user.click(await screen.findByRole('button', { name: 'Log out' }));

  expect(await welcomeHeading()).toBeVisible();
  expect(window.location.pathname).toBe('/login');
  expect(logout).toHaveBeenCalledExactlyOnceWith();
});

test('shows a logout error and stays on the home page', async () => {
  vi.mocked(logout).mockRejectedValue(
    new ApiError('internal', 'Logout failed', 500)
  );
  const { user } = renderApp('/');

  await user.click(await screen.findByRole('button', { name: 'Log out' }));

  const notifications = screen.getByRole('region', { name: 'Notifications' });
  const toast = await within(notifications).findByRole('status');
  expect(toast).toHaveTextContent('A server error occurred.');
  expect(toast).toHaveClass('alert-error');
  expect(window.location.pathname).toBe('/');
  expect(screen.getByText('No scripts yet')).toBeVisible();
  expect(logout).toHaveBeenCalledExactlyOnceWith();
});

test('switches to Chinese and restores it on a fresh render', async () => {
  const { user } = renderApp('/');
  const nav = await mainNavigation();
  expect(within(nav).getByRole('link', { name: 'Home' })).toBeVisible();

  await user.selectOptions(
    screen.getByRole('combobox', { name: 'Language' }),
    screen.getByRole('option', { name: '简体中文' })
  );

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
  const dark = await screen.findByRole('button', { name: 'Dark' });
  const system = screen.getByRole('button', { name: 'System' });

  await user.click(dark);

  expect(document.documentElement).toHaveAttribute('data-theme', 'midnight');
  expect(dark).toHaveAttribute('aria-pressed', 'true');
  expect(localStorage.getItem('moonfeed.theme')).toBe('dark');

  await user.click(system);

  expect(document.documentElement).not.toHaveAttribute('data-theme');
  expect(system).toHaveAttribute('aria-pressed', 'true');
  expect(dark).toHaveAttribute('aria-pressed', 'false');
  expect(localStorage.getItem('moonfeed.theme')).toBe('system');
});

test('applies the stored light theme at startup', async () => {
  localStorage.setItem('moonfeed.theme', 'light');
  renderApp('/');

  expect(await screen.findByRole('button', { name: 'Light' })).toHaveAttribute(
    'aria-pressed',
    'true'
  );
  expect(document.documentElement).toHaveAttribute('data-theme', 'moonlight');
});

test('navigates across the three sidebar destinations', async () => {
  const { user } = renderApp('/');
  const nav = within(await mainNavigation());
  const home = nav.getByRole('link', { name: 'Home' });
  const subscriptions = nav.getByRole('link', { name: 'Subscriptions' });
  const settings = nav.getByRole('link', { name: 'Settings' });
  expect(home).toHaveAttribute('aria-current', 'page');

  await user.click(subscriptions);
  expect(
    await screen.findByRole('heading', { name: 'Subscriptions' })
  ).toBeVisible();
  expect(subscriptions).toHaveAttribute('aria-current', 'page');
  expect(home).not.toHaveAttribute('aria-current');

  await user.click(settings);
  expect(
    await screen.findByRole('heading', { name: 'Settings' })
  ).toBeVisible();
  expect(settings).toHaveAttribute('aria-current', 'page');
  expect(subscriptions).not.toHaveAttribute('aria-current');

  await user.click(home);
  expect(await screen.findByRole('heading', { name: 'Home' })).toBeVisible();
  expect(home).toHaveAttribute('aria-current', 'page');
});

test.each([
  ['/scripts/new', 'New script'],
  ['/scripts/script-1', 'Daily headlines'],
])('opens the script workspace at %s', async (path, name) => {
  vi.mocked(get).mockResolvedValue(makeScriptDetail());
  renderApp(path);

  expect(await screen.findByRole('heading', { name })).toBeVisible();
  expect(window.location.pathname).toBe(path);
  expect(
    within(await mainNavigation()).getByRole('link', { name: 'Home' })
  ).toHaveClass('menu-active');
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
