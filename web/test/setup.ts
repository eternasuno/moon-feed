import '@testing-library/jest-dom/vitest';
import { afterEach, beforeEach, vi } from 'vitest';
import { getSession, getSettings } from '../src/api/client';
import * as feeds from '../src/api/feeds';
import * as scripts from '../src/api/scripts';
import * as tokens from '../src/api/tokens';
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

vi.mock(import('../src/api/feeds'));

vi.mock(import('../src/api/tokens'));

beforeEach(() => {
  vi.resetAllMocks();
  vi.mocked(scripts.getScriptDocs).mockResolvedValue('# Lua API');
  vi.mocked(scripts.list).mockResolvedValue([]);
  vi.mocked(scripts.stats).mockResolvedValue(makeStats());
  vi.mocked(scripts.listRuns).mockResolvedValue([]);
  vi.mocked(feeds.list).mockResolvedValue([]);
  vi.mocked(tokens.list).mockResolvedValue([]);
  vi.mocked(tokens.getApiDocs).mockResolvedValue('# External API');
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
