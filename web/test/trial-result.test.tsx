import { screen } from '@testing-library/dom';
import { beforeEach, expect, test, vi } from 'vitest';
import * as scripts from '../src/api/scripts';
import { makeScriptDetail, mockScriptDetail, trialSuccess } from './fixtures';
import { renderApp } from './render';

const detail = makeScriptDetail();

beforeEach(() => {
  mockScriptDetail(detail);
  vi.mocked(scripts.trial).mockResolvedValue(trialSuccess);
});

const runTrial = async () => {
  const { user } = renderApp(`/scripts/${detail.id}`);
  await user.click(await screen.findByRole('button', { name: 'Trial run' }));
  await screen.findByRole('button', { name: 'Expand all' });
  const [headline, mail] = ['Headline', 'Mail item'].map((name) =>
    screen.getByRole('heading', { name, level: 4 })
  );

  return { user, headline, mail };
};

const details = (heading: HTMLElement) => heading.closest('details');

test('expands and collapses all trial items', async () => {
  const { user, headline, mail } = await runTrial();

  await user.click(screen.getByRole('button', { name: 'Expand all' }));
  expect(details(headline)).toHaveAttribute('open');
  expect(details(mail)).toHaveAttribute('open');
  await user.click(screen.getByRole('button', { name: 'Collapse all' }));
  expect(details(headline)).not.toHaveAttribute('open');
  expect(details(mail)).not.toHaveAttribute('open');
});

test('the bulk toggle follows items opened and closed one by one', async () => {
  const { user, headline, mail } = await runTrial();

  await user.click(headline);
  expect(screen.getByRole('button', { name: 'Expand all' })).toBeVisible();
  await user.click(mail);
  const collapse = await screen.findByRole('button', { name: 'Collapse all' });
  await user.click(collapse);
  expect(details(headline)).not.toHaveAttribute('open');
  expect(details(mail)).not.toHaveAttribute('open');

  await user.click(headline);
  await user.click(screen.getByRole('button', { name: 'Expand all' }));
  expect(details(headline)).toHaveAttribute('open');
  expect(details(mail)).toHaveAttribute('open');
});
