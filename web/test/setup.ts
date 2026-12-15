import '@testing-library/jest-dom/vitest';
import { afterEach, beforeEach, vi } from 'vitest';
import { getSession, getSettings } from '../src/api/client';
import * as feeds from '../src/api/feeds';
import * as scripts from '../src/api/scripts';
import * as tokens from '../src/api/tokens';
import { makeSettings, makeStats } from './fixtures';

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

// happy-dom checks constraints but matches neither :invalid nor :enabled.
const formQuery = HTMLFormElement.prototype.querySelector;

HTMLFormElement.prototype.querySelector = function (selector: string) {
  const query = selector.replaceAll(':enabled', ':not([disabled])');
  if (!query.includes(':invalid')) return formQuery.call(this, query);

  const candidates = this.querySelectorAll<HTMLInputElement>(
    query.replaceAll(':invalid', '')
  );

  return (
    Array.from(candidates).find(
      (field) => field.willValidate && !field.validity.valid
    ) ?? null
  );
};

// happy-dom opens modal dialogs without applying autofocus.
const showModal = HTMLDialogElement.prototype.showModal;

HTMLDialogElement.prototype.showModal = function () {
  showModal.call(this);
  this.querySelector<HTMLElement>('[autofocus]')?.focus();
};

// happy-dom lacks the popover API. Restrict activation to form popovers so
// the shell's preference menu tests retain their own simulated controls.
const openPopover = 'data-popover-open';

const setPopover = (panel: HTMLElement, open: boolean) => {
  panel.toggleAttribute(openPopover, open);
  const event = new Event('toggle');
  Object.defineProperty(event, 'newState', { value: open ? 'open' : 'closed' });
  panel.dispatchEvent(event);
};

if (!HTMLElement.prototype.showPopover) {
  const matches = HTMLElement.prototype.matches;
  Object.defineProperty(HTMLElement.prototype, 'matches', {
    configurable: true,
    value(this: HTMLElement, selector: string) {
      if (selector === ':popover-open') return this.hasAttribute(openPopover);

      return matches.call(this, selector);
    },
  });
  HTMLElement.prototype.showPopover = function () {
    setPopover(this, true);
  };
  HTMLElement.prototype.hidePopover = function () {
    setPopover(this, false);
  };
  const style = document.createElement('style');
  style.textContent = `form [popover=auto]:not([${openPopover}]) { display: none }`;
  document.head.append(style);
  document.addEventListener('click', ({ target }) => {
    if (!(target instanceof Element)) return;

    const id = target
      .closest('form [popovertarget]')
      ?.getAttribute('popovertarget');
    const panel = id && document.getElementById(id);
    const current = document.querySelector<HTMLElement>(
      `form [${openPopover}]`
    );
    if (current && !current.contains(target)) current.hidePopover();
    if (panel && panel !== current) panel.showPopover();
  });
}

beforeEach(() => {
  vi.resetAllMocks();
  vi.mocked(scripts.list).mockResolvedValue([]);
  vi.mocked(scripts.stats).mockResolvedValue(makeStats());
  vi.mocked(scripts.listRuns).mockResolvedValue([]);
  vi.mocked(feeds.list).mockResolvedValue([]);
  vi.mocked(tokens.list).mockResolvedValue([]);
  vi.mocked(getSession).mockResolvedValue({ authenticated: true });
  vi.mocked(getSettings).mockResolvedValue(makeSettings());
  localStorage.clear();
  localStorage.setItem('moonfeed.locale', 'en');
});

afterEach(() => {
  localStorage.clear();
  document.documentElement.removeAttribute('data-theme');
  document.documentElement.removeAttribute('lang');
});
