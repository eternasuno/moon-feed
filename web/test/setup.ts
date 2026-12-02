import '@testing-library/jest-dom/vitest';
import { afterEach, beforeEach, vi } from 'vitest';
import { getSession, getSettings } from '../src/api/client';
import * as scripts from '../src/api/scripts';
import * as subscriptions from '../src/api/subscriptions';
import { makeSettings, makeStats } from './fixtures';
import { cleanupApp } from './render';

vi.mock(import('../src/api/client'), async (importOriginal) => ({
  ...(await importOriginal()),
  getSession: vi.fn(),
  login: vi.fn(),
  logout: vi.fn(),
  getSettings: vi.fn(),
  updateSettings: vi.fn(),
}));

vi.mock(import('../src/api/scripts'));

vi.mock(import('../src/api/subscriptions'));

beforeEach(() => {
  vi.resetAllMocks();
  vi.mocked(scripts.getScriptDocs).mockResolvedValue('# Lua API');
  vi.mocked(scripts.list).mockResolvedValue([]);
  vi.mocked(scripts.stats).mockResolvedValue(makeStats());
  vi.mocked(scripts.listRuns).mockResolvedValue([]);
  vi.mocked(subscriptions.list).mockResolvedValue([]);
  vi.mocked(getSession).mockResolvedValue({ authenticated: true });
  vi.mocked(getSettings).mockResolvedValue(makeSettings());
  localStorage.clear();
  localStorage.setItem('moonfeed.locale', 'en');
});

afterEach(() => {
  cleanupApp();
  localStorage.clear();
  document.documentElement.removeAttribute('data-theme');
  document.documentElement.removeAttribute('lang');
});
