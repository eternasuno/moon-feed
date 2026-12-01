import '@testing-library/jest-dom/vitest';
import { afterEach, beforeEach, vi } from 'vitest';
import { getSession, getSettings } from '../src/api/client';
import { makeSettings } from './fixtures';
import { cleanupApp } from './render';

vi.mock(import('../src/api/client'), async (importOriginal) => ({
  ...(await importOriginal()),
  getSession: vi.fn(),
  login: vi.fn(),
  logout: vi.fn(),
  getSettings: vi.fn(),
  updateSettings: vi.fn(),
}));

vi.mock(import('../src/api/feeds'));

vi.mock(import('../src/api/script'));

beforeEach(() => {
  vi.resetAllMocks();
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
