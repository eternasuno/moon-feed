import { screen, within } from '@testing-library/dom';
import { beforeEach, expect, test, vi } from 'vitest';
import { list } from '../src/api/feeds';
import { update } from '../src/api/scripts';
import { findEditor, replaceCode } from './editor';
import {
  deferred,
  makeFeed,
  makeScriptDetail,
  mockScriptDetail,
} from './fixtures';
import { renderApp } from './render';

const detail = makeScriptDetail({
  timeout_sec: 120,
  memory_mib: 64,
  cache_mib: 32,
});
const nameInput = () => screen.getByRole('textbox', { name: 'Script name' });
const dirty = () => screen.queryByText('Unsaved changes');
const save = () => screen.getByRole('button', { name: 'Save' });

beforeEach(() => {
  mockScriptDetail(detail);
  vi.mocked(list).mockResolvedValue([
    makeFeed(),
    makeFeed({ id: 'feed-2', name: 'Arts' }),
  ]);
});

const open = async () => {
  const { user } = renderApp(`/scripts/${detail.id}`);
  const editor = await findEditor();
  return { user, editor };
};

const settingsFields = () => {
  const panel = within(screen.getByRole('tabpanel', { name: 'Settings' }));
  const switches = panel.getAllByRole('switch');
  const limits = panel.getAllByRole('spinbutton');
  expect(switches).toHaveLength(5);
  expect(limits).toHaveLength(4);
  return [
    screen.getByRole('switch', { name: 'Scheduled runs' }),
    ...switches,
    ...limits,
  ];
};

const pickerFields = () => [
  screen.getByRole('searchbox', { name: 'Search feeds' }),
  screen.getByRole('checkbox', { name: 'Example News' }),
  screen.getByRole('checkbox', { name: 'Arts' }),
];

// Catch even a loading fallback inserted and removed between assertions.
const watchLoading = () => {
  const records: Array<MutationRecord> = [];
  const observer = new MutationObserver((changes) => records.push(...changes));
  observer.observe(document.body, { childList: true, subtree: true });
  return () => {
    records.push(...observer.takeRecords());
    observer.disconnect();
    return records.some((record) =>
      Array.from(record.addedNodes).some((node) =>
        node.textContent?.includes('Loading…')
      )
    );
  };
};

test.each([
  { panel: 'settings', role: 'tab', name: 'Settings', fields: settingsFields },
  {
    panel: 'feed picker',
    role: 'button',
    name: /^Feeds:/,
    fields: pickerFields,
  },
])(
  'saving with $panel open locks inputs and keeps the editor mounted',
  async ({ role, name, fields }) => {
    const patch = deferred<typeof detail>();
    vi.mocked(update).mockReturnValueOnce(patch.promise);
    const { user, editor } = await open();
    await user.type(nameInput(), 'x');
    await user.click(screen.getByRole(role, { name }));
    const button = save();
    const sawLoading = watchLoading();
    try {
      await user.keyboard('{Control>}s{/Control}');
      expect(update).toHaveBeenCalledOnce();
      expect(screen.getByLabelText('Lua script')).toBe(editor.contentDOM);
      expect(dirty()).toBeVisible();
      expect(button).toHaveAttribute('aria-busy', 'true');
      for (const input of [button, nameInput(), ...fields()]) {
        expect(input).toBeDisabled();
      }
      patch.resolve({ ...detail, name: `${detail.name}x` });
      await screen.findByText('Script saved.');
      expect(screen.getByLabelText('Lua script')).toBe(editor.contentDOM);
      expect(dirty()).toBeNull();
      expect(save()).toHaveAttribute('aria-busy', 'false');
      for (const input of [save(), nameInput(), ...fields()]) {
        expect(input).toBeEnabled();
      }
    } finally {
      expect(sawLoading()).toBe(false);
    }
  }
);

test('save trims the PATCH name and displays the returned name', async () => {
  vi.mocked(update).mockResolvedValueOnce({ ...detail, name: 'News' });
  const { user } = await open();
  await user.clear(nameInput());
  await user.type(nameInput(), '  News  ');
  expect(nameInput()).toHaveValue('  News  ');
  await user.click(save());
  await screen.findByText('Script saved.');
  expect(vi.mocked(update).mock.calls[0]?.[1].name).toBe('News');
  expect(nameInput()).toHaveValue('News');
});

test('typing in CodeMirror search keeps the script clean', async () => {
  const { user, editor } = await open();
  editor.focus();
  await user.keyboard('{Control>}f{/Control}');
  const search = within(editor.dom).getByRole('textbox', { name: 'Find' });
  await user.type(search, 'items');
  expect(search).toHaveValue('items');
  expect(dirty()).toBeNull();
});

test('editing the CodeMirror document marks the script dirty', async () => {
  const { editor } = await open();
  expect(dirty()).toBeNull();
  replaceCode(editor, `-- edited\n${detail.code}`);
  expect(await screen.findByText('Unsaved changes')).toBeVisible();
});
