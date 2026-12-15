import { ChangeSet, type Text } from '@codemirror/state';

export type Submission = 'save' | 'trial';

export const mapSubmittedLine = (
  doc: Text,
  changes: ChangeSet,
  number: number
) => {
  if (!Number.isSafeInteger(number) || number < 1 || number > doc.lines)
    return 'out-of-range';

  const line = doc.line(number);
  const end = number === doc.lines ? line.to : line.to + 1;
  let covered = line.from;
  changes.iterChangedRanges((from, to) => {
    if (from <= covered && to > covered) covered = to;
  });
  if (end > line.from && covered >= end) return 'deleted';

  return changes.mapPos(line.from, 1);
};

export const createSubmissionLines = () => {
  const active = new Map<Submission, { doc: Text; changes: ChangeSet }>();
  return {
    start(kind: Submission, doc: Text) {
      active.set(kind, { doc, changes: ChangeSet.empty(doc.length) });
      return () => active.delete(kind);
    },
    update(changes: ChangeSet) {
      for (const entry of active.values()) {
        entry.changes = entry.changes.compose(changes);
      }
    },
    resolve(kind: Submission, number: number, current: Text) {
      const entry = active.get(kind);
      if (!entry) return 'out-of-range';
      const position = mapSubmittedLine(entry.doc, entry.changes, number);
      if (typeof position !== 'number') return position;
      return current.lineAt(position).number;
    },
  };
};
