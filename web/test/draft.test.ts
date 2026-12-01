import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { createDraft } from '../src/components/script/draft';

const draftKey = 'moonfeed.draft.x';

beforeEach(() => {
  vi.useFakeTimers();
});

afterEach(() => {
  vi.useRealTimers();
});

test('reads the latest draft after its 350 ms debounce', () => {
  const draft = createDraft('x');
  expect(draft.read()).toBeNull();

  draft.schedule('older draft');
  vi.advanceTimersByTime(200);
  draft.schedule('newer draft');

  vi.advanceTimersByTime(349);
  expect(localStorage.getItem(draftKey)).toBeNull();

  vi.advanceTimersByTime(1);
  expect(localStorage.getItem(draftKey)).toBe('newer draft');
  expect(draft.read()).toBe('newer draft');
});

test('removes a stored draft when null is scheduled', () => {
  localStorage.setItem(draftKey, 'return item');
  createDraft('x').schedule(null);

  vi.advanceTimersByTime(350);
  expect(localStorage.getItem(draftKey)).toBeNull();
});

test('flush writes pending code immediately and skips idle writes', () => {
  const draft = createDraft('x');
  draft.schedule('return item');
  draft.flush();
  expect(localStorage.getItem(draftKey)).toBe('return item');

  localStorage.setItem(draftKey, 'another draft');
  draft.flush();
  vi.advanceTimersByTime(350);
  expect(localStorage.getItem(draftKey)).toBe('another draft');
});

test('swallows storage write errors', () => {
  const setItem = vi.fn(() => {
    throw new Error('storage unavailable');
  });
  vi.stubGlobal('localStorage', { setItem });

  try {
    createDraft('x').schedule('return item');
    expect(() => vi.advanceTimersByTime(350)).not.toThrow();
    expect(setItem).toHaveBeenCalledExactlyOnceWith(draftKey, 'return item');
  } finally {
    vi.unstubAllGlobals();
  }
});
