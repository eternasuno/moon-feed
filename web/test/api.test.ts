import { expect, test, vi } from 'vitest';
import { translateError } from '../src/i18n';
import { en } from '../src/i18n/messages/common';
import { makeFeed, makeSettings, stubFetch } from './fixtures';

const { ApiError, getSession, login, request, updateSettings } =
  await vi.importActual<typeof import('../src/api/client')>(
    '../src/api/client'
  );

const feeds =
  await vi.importActual<typeof import('../src/api/feeds')>('../src/api/feeds');

const { getScriptDocs, runNow, trial } =
  await vi.importActual<typeof import('../src/api/scripts')>(
    '../src/api/scripts'
  );

const json = (data: unknown, status = 200) =>
  new Response(JSON.stringify(data), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });

const t: Parameters<typeof translateError>[1] = (key) => key;

test('maps the server error envelope to an ApiError', async () => {
  stubFetch().mockResolvedValue(
    json(
      {
        error: {
          code: 'validation',
          message: 'Timeout must be positive',
          field: 'default_timeout_sec',
        },
      },
      422
    )
  );

  const result = updateSettings(makeSettings());

  await expect(result).rejects.toBeInstanceOf(ApiError);
  await expect(result).rejects.toMatchObject({
    code: 'validation',
    message: 'Timeout must be positive',
    status: 422,
    field: 'default_timeout_sec',
  });
});

test.each([
  {
    body: 'Unauthorized',
    status: 401,
    statusText: 'Access denied',
    code: 'unauthorized',
    message: 'Access denied',
  },
  {
    body: 'Service unavailable',
    status: 503,
    statusText: '',
    code: 'internal',
    message: 'HTTP 503',
  },
  {
    body: '{"error":{"code":"validation"}}',
    status: 401,
    statusText: '',
    code: 'unauthorized',
    message: 'HTTP 401',
  },
  {
    body: '{"error":{"code":17,"message":"Malformed"}}',
    status: 502,
    statusText: 'Bad Gateway',
    code: 'internal',
    message: 'Bad Gateway',
  },
])('uses $code and "$message" for $status with body $body', async (row) => {
  const { body, status, statusText, code, message } = row;
  stubFetch().mockResolvedValue(new Response(body, { status, statusText }));

  const result = getSession();

  await expect(result).rejects.toBeInstanceOf(ApiError);
  await expect(result).rejects.toMatchObject({ code, message, status });
});

test('wraps fetch rejection as a network ApiError', async () => {
  stubFetch().mockRejectedValue(new TypeError('Connection lost'));

  const result = request('/api/scripts');

  await expect(result).rejects.toBeInstanceOf(ApiError);
  await expect(result).rejects.toMatchObject({
    code: 'network',
    status: 0,
    message: 'Connection lost',
  });
});

test('preserves the signal reason when a fetch is cancelled', async () => {
  const controller = new AbortController();
  const error = new DOMException('Cancelled', 'AbortError');
  const fetchMock = stubFetch().mockImplementation(async (_path, init) => {
    expect(init?.signal).toBe(controller.signal);
    expect(init?.signal?.aborted).toBe(false);
    controller.abort(error);
    throw new TypeError('Fetch interrupted');
  });

  await expect(
    request('/api/scripts', { signal: controller.signal })
  ).rejects.toBe(error);
  expect(fetchMock).toHaveBeenCalledTimes(1);
});

test.each([
  { method: 'GET', contentType: null },
  { method: 'POST', contentType: 'application/json' },
  { method: 'PUT', contentType: 'application/json' },
  { method: 'PATCH', contentType: 'application/json' },
  { method: 'DELETE', contentType: 'application/json' },
])(
  'sends $method with same-origin credentials and Content-Type $contentType',
  async ({ method, contentType }) => {
    const fetchMock = stubFetch().mockResolvedValue(
      new Response(null, { status: 204 })
    );

    await request('/api/scripts', { method });

    expect(fetchMock).toHaveBeenCalledExactlyOnceWith(
      '/api/scripts',
      expect.objectContaining({ method, credentials: 'same-origin' })
    );
    const headers = new Headers(fetchMock.mock.calls[0]?.[1]?.headers);
    expect(headers.get('Content-Type')).toBe(contentType);
  }
);

test('sends JSON for login and settings and reads the responses', async () => {
  const settings = makeSettings();
  const saved = {
    ...settings,
    concurrency: 3,
  };
  const { signal } = new AbortController();
  const fetchMock = stubFetch()
    .mockResolvedValueOnce(new Response(null, { status: 204 }))
    .mockResolvedValueOnce(json(saved));

  await expect(login('test-password')).resolves.toBeUndefined();
  await expect(updateSettings(settings, signal)).resolves.toEqual(saved);

  expect(fetchMock).toHaveBeenCalledTimes(2);
  expect(fetchMock).toHaveBeenNthCalledWith(
    1,
    '/api/login',
    expect.objectContaining({
      method: 'POST',
      body: JSON.stringify({ password: 'test-password' }),
    })
  );
  expect(fetchMock).toHaveBeenNthCalledWith(
    2,
    '/api/settings',
    expect.objectContaining({ method: 'PUT', body: JSON.stringify(settings) })
  );
  expect(fetchMock.mock.calls[1]?.[1]?.signal).toBe(signal);
});

test.each([
  { page: '/', path: '/api/scripts', replacement: ['/login'] },
  { page: '/login', path: '/api/scripts', replacement: [] },
  { page: '/', path: '/api/login', replacement: [] },
  { page: '/', path: '/api/session', replacement: [] },
])(
  'uses location.replace($replacement) on a 401 from $path at $page',
  async ({ page, path, replacement }) => {
    window.history.replaceState(null, '', page);
    const replace = vi
      .spyOn(window.location, 'replace')
      .mockImplementation(() => {});
    const fetchMock = stubFetch().mockResolvedValue(
      json(
        { error: { code: 'unauthorized', message: 'Sign in required' } },
        401
      )
    );

    await expect(request(path)).rejects.toMatchObject({ status: 401 });

    expect(fetchMock).toHaveBeenCalledExactlyOnceWith(path, expect.anything());
    expect(replace.mock.calls).toEqual(replacement.map((url) => [url]));
  }
);

test('reads a Markdown response as text', async () => {
  const markdown = '# Docs\n\nUse `ctx.log`.';
  const fetchMock = stubFetch().mockResolvedValue(
    new Response(markdown, {
      headers: { 'Content-Type': 'text/markdown; charset=utf-8' },
    })
  );

  await expect(getScriptDocs()).resolves.toBe(markdown);
  expect(fetchMock).toHaveBeenCalledExactlyOnceWith(
    '/api/script-docs',
    expect.anything()
  );
});

test('lists and updates feeds through the feeds API', async () => {
  const feed = makeFeed({ id: 'feed/1', max_items: null });
  const patch = { max_items: null };
  const fetchMock = stubFetch()
    .mockResolvedValueOnce(json([feed]))
    .mockResolvedValueOnce(json(feed));

  await expect(feeds.list()).resolves.toEqual([feed]);
  await expect(feeds.update(feed.id, patch)).resolves.toEqual(feed);

  expect(fetchMock).toHaveBeenNthCalledWith(1, '/api/feeds', expect.anything());
  expect(fetchMock).toHaveBeenNthCalledWith(
    2,
    '/api/feeds/feed%2F1',
    expect.objectContaining({ method: 'PATCH', body: JSON.stringify(patch) })
  );
});

test('posts an encoded run request without a body and translates conflicts', async () => {
  const id = 'a/b +?';
  const fetchMock = stubFetch()
    .mockResolvedValueOnce(new Response(null, { status: 204 }))
    .mockResolvedValueOnce(
      json({ error: { code: 'conflict', message: 'Changed' } }, 409)
    );

  await expect(runNow(id)).resolves.toBeUndefined();
  expect(fetchMock).toHaveBeenCalledExactlyOnceWith(
    '/api/scripts/a%2Fb%20%2B%3F/run',
    expect.objectContaining({ method: 'POST' })
  );
  const options = fetchMock.mock.calls[0]?.[1];
  expect(options?.body).toBeUndefined();
  expect(new Headers(options?.headers).get('Content-Type')).toBe(
    'application/json'
  );

  const conflict = await runNow(id).catch((error: unknown) => error);
  expect(conflict).toMatchObject({ code: 'conflict', status: 409 });
  expect(
    translateError(conflict, (key) =>
      key === 'errors.conflict' ? en[key] : key
    )
  ).toBe('The script’s state changed (paused or running).');
});

test('posts the trial wire payload and reads the trial envelope', async () => {
  const input = {
    code: 'return nil',
    feed_ids: ['feed-1'],
    timeout_sec: 90,
    memory_mib: 64,
  };
  const outcome = {
    ok: false,
    error: 'invalid return value',
    logs: [],
    feed: null,
    xml: '',
    elapsed_ms: 5,
  };
  const fetchMock = stubFetch().mockResolvedValue(json(outcome));

  await expect(trial(input)).resolves.toEqual(outcome);
  expect(fetchMock).toHaveBeenCalledExactlyOnceWith(
    '/api/trial',
    expect.objectContaining({ method: 'POST', body: JSON.stringify(input) })
  );
});

test('translates a non-ApiError as an internal error', () => {
  expect(translateError(new Error('Unexpected exception'), t)).toBe(
    'errors.internal'
  );
});

test('returns the server message for an unknown code', () => {
  const message = 'Script already archived';

  expect(translateError(new ApiError('script_archived', message, 409), t)).toBe(
    message
  );
});
