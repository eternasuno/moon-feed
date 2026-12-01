import { StreamLanguage } from '@codemirror/language';
import { lua } from '@codemirror/legacy-modes/mode/lua';
import {
  Compartment,
  EditorState,
  StateEffect,
  StateField,
} from '@codemirror/state';
import { Decoration, type DecorationSet, EditorView } from '@codemirror/view';
import { basicSetup } from 'codemirror';
import { ApiError } from '../../api';
import type { Locale } from '../../i18n';
import { en, zh } from '../../i18n/messages/script';

const markErrorLine = StateEffect.define<number>();

const errorLine = StateField.define<DecorationSet>({
  create: () => Decoration.none,
  update: (marks, transaction) => {
    if (transaction.docChanged) return Decoration.none;

    for (const effect of transaction.effects) {
      if (effect.is(markErrorLine)) {
        return Decoration.set([
          Decoration.line({ class: 'bg-error/20!' }).range(effect.value),
        ]);
      }
    }

    return marks;
  },
  provide: (field) => EditorView.decorations.from(field),
});

const luaLanguage = StreamLanguage.define(lua);

const editorLanguage = new Compartment();

type EditorLanguage = { label: string; locale: Locale };

const localizedEditor = ({ label, locale }: EditorLanguage) => {
  const phrases: Record<string, string> = {};
  for (const [key, value] of Object.entries(locale === 'zh' ? zh : en)) {
    if (key.startsWith('script.cm.'))
      phrases[key.slice('script.cm.'.length)] = value;
  }

  return [
    EditorView.contentAttributes.of({ 'aria-label': label }),
    EditorState.phrases.of(phrases),
  ];
};

export const createLuaEditor = (
  parent: HTMLElement,
  code: string,
  language: EditorLanguage,
  onChange: (code: string) => void
) => {
  const extensions = () => [
    basicSetup,
    luaLanguage,
    errorLine,
    editorLanguage.of(localizedEditor(language)),
    EditorView.lineWrapping,
    EditorView.updateListener.of((update) => {
      if (update.docChanged) onChange(update.state.doc.toString());
    }),
  ];
  const view = new EditorView({
    parent,
    doc: code,
    extensions: extensions(),
  });

  return {
    view,
    reset: (doc: string) => {
      view.setState(EditorState.create({ doc, extensions: extensions() }));
    },
    localize: (next: EditorLanguage) => {
      if (next.locale === language.locale) return;

      language = next;
      view.dispatch({
        effects: editorLanguage.reconfigure(localizedEditor(next)),
      });
    },
  };
};

export const highlightScriptError = (view: EditorView, error: unknown) => {
  if (!(error instanceof ApiError) || error.code !== 'script') return;

  const line = Number(/\bscript:(\d+):/.exec(error.message)?.[1]);
  if (!Number.isSafeInteger(line) || line < 1 || line > view.state.doc.lines) {
    return;
  }

  const position = view.state.doc.line(line).from;
  view.dispatch({
    effects: [
      markErrorLine.of(position),
      EditorView.scrollIntoView(position, { y: 'center' }),
    ],
  });
};
