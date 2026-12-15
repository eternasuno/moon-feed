import { ChangeSet, type ChangeSpec, Text } from '@codemirror/state';
import { expect, test } from 'vitest';
import { createSubmissionLines } from '../src/components/script/submission-lines';

const documentLines = ['one', 'two', 'three'];

const track = (lines = documentLines) => {
  const tracker = createSubmissionLines();
  let doc = Text.of(lines);
  const dispose = tracker.start('save', doc);
  return {
    dispose,
    startTrial: () => tracker.start('trial', doc),
    saveLine: (line: number) => tracker.resolve('save', line, doc),
    trialLine: (line: number) => tracker.resolve('trial', line, doc),
    edit(spec: ChangeSpec) {
      const changes = ChangeSet.of(spec, doc.length);
      doc = changes.apply(doc);
      tracker.update(changes);
    },
  };
};

test('keeps the submitted line in an unchanged document', () => {
  expect(track().saveLine(2)).toBe(2);
});

test.each([
  ['inserting lines above', { from: 0, insert: 'a\nb\n' }, 4],
  ['inserting text at the start', { from: 4, insert: 'a' }, 2],
  ['editing the line', { from: 5, to: 6, insert: 'W' }, 2],
  ['joining the previous line', { from: 3, to: 4 }, 1],
  ['joining the next line', { from: 7, to: 8 }, 2],
  ['removing only the text', { from: 4, to: 7 }, 2],
  ['removing the entire line', { from: 4, to: 8 }, 'deleted'],
  ['replacing the document', { from: 0, to: 13, insert: 'new' }, 'deleted'],
] as const)('maps line two after %s', (_, change, expected) => {
  const submission = track();
  submission.edit(change);
  expect(submission.saveLine(2)).toBe(expected);
});

test('deleting the last line needs no trailing break', () => {
  const submission = track();
  submission.edit({ from: 8, to: 13 });
  expect(submission.saveLine(3)).toBe('deleted');
});

test('deleting an empty line removes its mark', () => {
  const submission = track(['one', '', 'three']);
  submission.edit({ from: 4, to: 5 });
  expect(submission.saveLine(2)).toBe('deleted');
});

test('checks bounds against the submitted document', () => {
  const submission = track();
  submission.edit({ from: 0, insert: '\n' });
  expect(submission.saveLine(0)).toBe('out-of-range');
  expect(submission.saveLine(4)).toBe('out-of-range');
});

test('save and trial track edits from their own submissions until disposed', () => {
  const submission = track();
  submission.edit({ from: 0, insert: 'before\n' });
  const disposeTrial = submission.startTrial();
  submission.edit({ from: 0, insert: 'more\n' });
  expect(submission.saveLine(2)).toBe(4);
  expect(submission.trialLine(2)).toBe(3);
  submission.dispose();
  submission.edit({ from: 0, insert: '\n' });
  expect(submission.saveLine(2)).toBe('out-of-range');
  expect(submission.trialLine(2)).toBe(4);
  disposeTrial();
  expect(submission.trialLine(2)).toBe('out-of-range');
});
