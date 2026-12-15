import { fireEvent, screen, waitFor, within } from '@testing-library/dom';
import { flush } from 'solid-js';
import { expect, test, vi } from 'vitest';
import { ApiError } from '../src/api/client';
import { create, list } from '../src/api/feeds';
import { parseOpml } from '../src/pages/opml';
import { deferred, makeFeed } from './fixtures';
import { renderApp } from './render';

const opml = (body: string) => `<opml><body>${body}</body></opml>`;

const file = (xml: string) =>
  new File([xml], 'feeds.opml', { type: 'text/xml' });

const openImport = async () => {
  localStorage.setItem('moonfeed.locale', 'zh');
  vi.mocked(list).mockResolvedValue([makeFeed()]);
  const { user } = renderApp('/feeds');
  await user.click(await screen.findByRole('button', { name: '导入 OPML' }));
  const dialog = await screen.findByRole('dialog', { name: '导入 OPML' });
  const view = within(dialog);
  const input = view.getByLabelText('OPML 文件');

  return { user, dialog, view, input };
};

test('flattens nested folders in document order and trims URLs and names', () => {
  const xml = opml(`
    <outline text="Folder">
      <outline xmlUrl=" https://example.com/a " title=" A " text="Other"/>
      <outline><outline xmlUrl="https://example.com/b" title=" " text=" B "/></outline>
    </outline>
    <outline title="Ignored" xmlUrl=" "/>
    <outline xmlUrl="https://example.com/c" text=" "/>
  `);
  expect(parseOpml(xml)).toStrictEqual({
    entries: [
      { url: 'https://example.com/a', name: 'A' },
      { url: 'https://example.com/b', name: 'B' },
      { url: 'https://example.com/c' },
    ],
  });
});

test('the empty state offers a second Import OPML action', async () => {
  const { user } = renderApp('/feeds');
  await screen.findByText('No feeds yet');
  const actions = screen.getAllByRole('button', { name: 'Import OPML' });
  expect(actions).toHaveLength(2);
  await user.click(actions[1]);
  expect(
    await screen.findByRole('dialog', { name: 'Import OPML' })
  ).toBeVisible();
});

test('closing after importing from the empty state refreshes and focuses the header action', async () => {
  vi.mocked(list).mockResolvedValueOnce([]).mockResolvedValue([makeFeed()]);
  vi.mocked(create).mockResolvedValue(makeFeed());
  const { user } = renderApp('/feeds');
  await screen.findByText('No feeds yet');
  const [header, empty] = screen.getAllByRole('button', {
    name: 'Import OPML',
  });
  await user.click(empty);
  const dialog = await screen.findByRole('dialog', { name: 'Import OPML' });
  const view = within(dialog);
  await user.upload(
    view.getByLabelText('OPML file'),
    file(opml('<outline xmlUrl="https://example.com/a"/>'))
  );
  await user.click(await view.findByRole('button', { name: /^Import 1/ }));
  await view.findByText('Imported 1, failed 0');
  expect(list).toHaveBeenCalledTimes(1);
  await user.click(view.getByRole('button', { name: 'Close' }));
  await waitFor(() => expect(screen.queryByText('No feeds yet')).toBeNull());
  expect(list).toHaveBeenCalledTimes(2);
  expect(dialog).not.toBeInTheDocument();
  await waitFor(() => expect(header).toHaveFocus());
});

test('closing after only failures does not refresh the list', async () => {
  const { user, dialog, view, input } = await openImport();
  vi.mocked(create).mockRejectedValue(
    new ApiError('validation', 'upstream returned HTTP 503', 400, 'url')
  );
  await user.upload(
    input,
    file(opml('<outline xmlUrl="https://example.com/a"/>'))
  );
  await user.click(
    await view.findByRole('button', { name: '导入 1 个订阅源' })
  );
  await view.findByText('已导入 0 个，失败 1 个');
  await user.click(view.getByRole('button', { name: '关闭' }));
  await waitFor(() => expect(dialog).not.toBeInTheDocument());
  expect(list).toHaveBeenCalledTimes(1);
});

test.each([
  [
    '<opml><body><outline xmlUrl="https://example.com/a"/></opml>',
    '文件不是有效的 XML。',
  ],
  [
    opml('<outline text="Folder"><outline xmlUrl=" "/></outline>'),
    '文件中没有订阅源网址。',
  ],
])('rejects %s without leaving an importable preview', async (xml, message) => {
  const { user, view, input } = await openImport();
  await user.upload(
    input,
    file(opml('<outline xmlUrl="https://example.com/a"/>'))
  );
  await view.findByRole('button', { name: '导入 1 个订阅源' });
  await user.upload(input, file(xml));
  expect(await view.findByRole('alert')).toHaveTextContent(message);
  expect(view.queryByRole('checkbox')).toBeNull();
  expect(view.getByRole('button', { name: /导入/ })).toBeDisabled();
  expect(create).not.toHaveBeenCalled();
});

const preview = opml(`
  <outline xmlUrl="${makeFeed().url}" title="Saved"/>
  <outline xmlUrl="https://example.com/a" title="First"/>
  <outline xmlUrl=" https://example.com/a " title="Repeat"/>
  <outline xmlUrl="https://example.com/b"/>
`);

test('select all covers only new URLs and reflects partial selection', async () => {
  const { user, view, input } = await openImport();
  await user.upload(input, file(preview));
  const all = await view.findByRole('checkbox', { name: '全选' });
  const first = view.getByRole('checkbox', { name: 'First' });
  const unnamed = view.getByRole('checkbox', { name: 'https://example.com/b' });
  const rows = view.getAllByRole('listitem');
  expect(rows[0]).toHaveTextContent('已存在');
  expect(rows[2]).toHaveTextContent('文件内重复');
  expect(rows[3]).toHaveTextContent('使用上游标题');
  expect(all).toBeChecked();
  expect(first).toBeChecked();
  expect(unnamed).toBeChecked();
  expect(view.getByRole('button', { name: '导入 2 个订阅源' })).toBeEnabled();
  await user.click(first);
  expect(all).toBePartiallyChecked();
  expect(view.getByRole('button', { name: '导入 1 个订阅源' })).toBeEnabled();
  await user.click(all);
  expect(first).toBeChecked();
  expect(unnamed).toBeChecked();
  for (const name of ['Saved', 'Repeat']) {
    const skipped = view.getByRole('checkbox', { name });
    expect(skipped).not.toBeChecked();
    expect(skipped).toBeDisabled();
  }

  await user.click(all);
  expect(first).not.toBeChecked();
  expect(unnamed).not.toBeChecked();
  expect(view.getByRole('button', { name: '导入 0 个订阅源' })).toBeDisabled();
});

test('imports only checked URLs and omits a missing name', async () => {
  const { user, view, input } = await openImport();
  vi.mocked(create).mockResolvedValue(makeFeed());
  await user.upload(input, file(preview));
  await user.click(await view.findByRole('checkbox', { name: 'First' }));
  await user.click(view.getByRole('button', { name: '导入 1 个订阅源' }));
  await view.findByText('已导入 1 个，失败 0 个');
  expect(vi.mocked(create).mock.calls.map(([body]) => body)).toStrictEqual([
    { url: 'https://example.com/b', max_items: null },
  ]);
});

test('locks the dialog and starts a fifth request only after one settles', async () => {
  const { user, dialog, view, input } = await openImport();
  const feed = makeFeed();
  const first = deferred<typeof feed>();
  const rest = deferred<typeof feed>();
  vi.mocked(create)
    .mockReturnValueOnce(first.promise)
    .mockReturnValue(rest.promise);
  const outlines = Array.from(
    { length: 5 },
    (_, i) => `<outline xmlUrl="https://example.com/${i}"/>`
  );
  await user.upload(input, file(opml(outlines.join(''))));
  const submit = await view.findByRole('button', { name: '导入 5 个订阅源' });
  await user.click(submit);
  expect(view.getByRole('status')).toHaveTextContent('0 / 5');
  expect(submit).toBeDisabled();
  expect(input).toBeDisabled();
  for (const box of view.getAllByRole('checkbox')) expect(box).toBeDisabled();
  expect(view.getByRole('button', { name: '关闭' })).toBeDisabled();
  expect(fireEvent(dialog, new Event('cancel', { cancelable: true }))).toBe(
    false
  );
  flush();
  expect(dialog).toBeVisible();
  expect(create).toHaveBeenCalledTimes(4);
  first.resolve(feed);
  await view.findByText('1 / 5');
  expect(create).toHaveBeenCalledTimes(5);
  expect(list).toHaveBeenCalledTimes(1);
  rest.resolve(feed);
  await view.findByText('已导入 5 个，失败 0 个');
});

test('keeps mixed results open, resets on a new file and refreshes once on close', async () => {
  const { user, dialog, view, input } = await openImport();
  const error = new ApiError(
    'validation',
    'upstream returned HTTP 503',
    400,
    'url'
  );
  vi.mocked(create)
    .mockResolvedValueOnce(makeFeed())
    .mockRejectedValueOnce(error);
  await user.upload(input, file(preview));
  await user.click(
    await view.findByRole('button', { name: '导入 2 个订阅源' })
  );
  await view.findByText('已导入 1 个，失败 1 个');
  expect(dialog).toBeVisible();
  expect(list).toHaveBeenCalledTimes(1);
  expect(create).toHaveBeenCalledTimes(2);
  expect(create).toHaveBeenNthCalledWith(
    1,
    { url: 'https://example.com/a', name: 'First', max_items: null },
    expect.any(AbortSignal)
  );
  const rows = view.getAllByRole('listitem');
  expect(rows[1]).toHaveTextContent('已导入');
  expect(rows[3]).toHaveTextContent('失败');
  expect(rows[3]).toHaveTextContent('请检查输入。 upstream returned HTTP 503');
  await user.upload(
    input,
    file(opml('<outline text="New" xmlUrl="https://example.com/new"/>'))
  );
  expect(await view.findByRole('checkbox', { name: 'New' })).toBeChecked();
  expect(view.getAllByRole('listitem')).toHaveLength(1);
  expect(view.getByRole('status')).toBeEmptyDOMElement();
  expect(dialog).not.toHaveTextContent(/已导入|失败|503/);
  expect(view.getByRole('button', { name: '导入 1 个订阅源' })).toBeEnabled();
  expect(list).toHaveBeenCalledTimes(1);
  await user.click(view.getByRole('button', { name: '关闭' }));
  await waitFor(() => expect(list).toHaveBeenCalledTimes(2));
  expect(dialog).not.toBeInTheDocument();
});
