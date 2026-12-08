import { EditorView } from '@codemirror/view';
import { screen } from '@testing-library/dom';

export const findEditor = async () => {
  const content = await screen.findByLabelText('Lua script');
  const view = EditorView.findFromDOM(content);
  if (!view) throw new Error('Could not find the Lua CodeMirror editor');

  return view;
};

export const replaceCode = (editor: EditorView, code: string) => {
  editor.dispatch({
    changes: { from: 0, to: editor.state.doc.length, insert: code },
  });
};
