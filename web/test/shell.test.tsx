import { screen, waitFor, within } from '@testing-library/dom';
import { expect, test, vi } from 'vitest';
import { ApiError, getSession, login, logout } from '../src/api/client';
import { getFeed, getFeeds } from '../src/api/feeds';
import { getProcessor, getScriptDocs } from '../src/api/script';
import { deferred, makeFeed } from './fixtures';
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

test('submits the password and opens the feed list after login', async () => {
  vi.mocked(getFeeds).mockResolvedValue([]);
  const { user } = renderApp('/login');
  await welcomeHeading();

  await user.type(screen.getByLabelText('Password'), 'example-password');
  await user.click(screen.getByRole('button', { name: 'Sign in' }));

  expect(await screen.findByText('No feeds yet')).toBeVisible();
  expect(window.location.pathname).toBe('/');
  expect(login).toHaveBeenCalledExactlyOnceWith('example-password');
  expect(getSession).toHaveBeenCalledExactlyOnceWith(expect.any(AbortSignal));
});

test('logs out and returns to login', async () => {
  vi.mocked(getFeeds).mockResolvedValue([]);
  const { user } = renderApp('/');

  await user.click(await screen.findByRole('button', { name: 'Log out' }));

  expect(await welcomeHeading()).toBeVisible();
  expect(window.location.pathname).toBe('/login');
  expect(logout).toHaveBeenCalledExactlyOnceWith();
});

test('shows a logout error and stays on the feed list', async () => {
  vi.mocked(getFeeds).mockResolvedValue([]);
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
  expect(screen.getByText('No feeds yet')).toBeVisible();
  expect(logout).toHaveBeenCalledExactlyOnceWith();
});

test('switches to Chinese and restores it on a fresh render', async () => {
  vi.mocked(getFeeds).mockResolvedValue([]);
  const { user } = renderApp('/');
  const nav = await mainNavigation();
  expect(within(nav).getByRole('link', { name: 'Feeds' })).toBeVisible();

  await user.selectOptions(
    screen.getByRole('combobox', { name: 'Language' }),
    screen.getByRole('option', { name: '简体中文' })
  );

  expect(
    await within(nav).findByRole('link', { name: '订阅源' })
  ).toBeVisible();
  expect(document.documentElement).toHaveAttribute('lang', 'zh');
  expect(localStorage.getItem('moonfeed.locale')).toBe('zh');

  cleanupApp();
  document.documentElement.lang = 'en';
  renderApp('/');

  expect(await screen.findByRole('link', { name: '订阅源' })).toBeVisible();
  expect(document.documentElement).toHaveAttribute('lang', 'zh');
});

test('stores dark theme and clears it for System', async () => {
  vi.mocked(getFeeds).mockResolvedValue([]);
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
  vi.mocked(getFeeds).mockResolvedValue([]);
  localStorage.setItem('moonfeed.theme', 'light');
  renderApp('/');

  expect(await screen.findByRole('button', { name: 'Light' })).toHaveAttribute(
    'aria-pressed',
    'true'
  );
  expect(document.documentElement).toHaveAttribute('data-theme', 'moonlight');
});

test('links from the sidebar and marks Feeds on Script', async () => {
  vi.mocked(getFeed).mockResolvedValue(makeFeed({ id: 'abc' }));
  vi.mocked(getProcessor).mockResolvedValue({ code: '' });
  vi.mocked(getScriptDocs).mockResolvedValue('# Script reference');
  renderApp('/feeds/abc/script');

  expect(
    await screen.findByRole('heading', { name: 'Script reference' })
  ).toBeVisible();
  const nav = within(await mainNavigation());
  const feeds = nav.getByRole('link', { name: 'Feeds' });
  const newFeed = nav.getByRole('link', { name: 'New feed' });
  const settings = nav.getByRole('link', { name: 'Settings' });
  expect(window.location.pathname).toBe('/feeds/abc/script');
  expect(feeds).toHaveAttribute('href', '/');
  expect(newFeed).toHaveAttribute('href', '/feeds/new');
  expect(settings).toHaveAttribute('href', '/settings');
  expect(feeds).toHaveClass('menu-active');
  expect(newFeed).not.toHaveClass('menu-active');
  expect(settings).not.toHaveClass('menu-active');
});

test('highlights only New feed at /feeds/new', async () => {
  renderApp('/feeds/new');

  const nav = within(await mainNavigation());
  expect(window.location.pathname).toBe('/feeds/new');
  expect(nav.getByRole('link', { name: 'New feed' })).toHaveClass(
    'menu-active'
  );
  expect(nav.getByRole('link', { name: 'Feeds' })).not.toHaveClass(
    'menu-active'
  );
  expect(nav.getByRole('link', { name: 'Settings' })).not.toHaveClass(
    'menu-active'
  );
});

test('redirects an unknown path to the feed list', async () => {
  vi.mocked(getFeeds).mockResolvedValue([]);
  renderApp('/nope');

  expect(await screen.findByText('No feeds yet')).toBeVisible();
  expect(window.location.pathname).toBe('/');
});

test('opens the mobile menu and closes it on navigation', async () => {
  vi.mocked(getFeeds).mockResolvedValue([]);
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
