import {
  HighlightStyle,
  StreamLanguage,
  syntaxHighlighting,
} from '@codemirror/language';
import { lua } from '@codemirror/legacy-modes/mode/lua';
import {
  Compartment,
  EditorState,
  StateEffect,
  StateField,
} from '@codemirror/state';
import {
  Decoration,
  type DecorationSet,
  EditorView,
  keymap,
} from '@codemirror/view';
import { tags } from '@lezer/highlight';
import { basicSetup } from 'codemirror';
import type { Locale } from '../../i18n';

const markErrorLine = StateEffect.define<number | null>();

const errorLine = StateField.define<DecorationSet>({
  create: () => Decoration.none,
  update: (marks, transaction) => {
    if (transaction.docChanged) return Decoration.none;

    for (const effect of transaction.effects) {
      if (effect.is(markErrorLine)) {
        if (effect.value === null) return Decoration.none;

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

const themeHighlight = HighlightStyle.define([
  { tag: tags.keyword, color: 'var(--color-primary)', fontWeight: '600' },
  {
    tag: [tags.string, tags.special(tags.string)],
    color: 'var(--color-success)',
  },
  { tag: [tags.number, tags.bool, tags.null], color: 'var(--color-secondary)' },
  {
    tag: tags.comment,
    color: 'color-mix(in oklab, var(--color-base-content) 50%, transparent)',
    fontStyle: 'italic',
  },
  {
    tag: [tags.function(tags.variableName), tags.standard(tags.variableName)],
    color: 'var(--color-accent)',
  },
  { tag: tags.operator, color: 'var(--color-info)' },
]);

const editorTheme = EditorView.theme({
  '&': {
    maxHeight: '75vh',
    backgroundColor: 'var(--color-base-100)',
    color: 'var(--color-base-content)',
  },
  '.cm-content, .cm-gutter': { minHeight: '24rem' },
  '.cm-content': {
    caretColor: 'var(--color-base-content)',
    fontFamily: 'var(--font-mono)',
  },
  '.cm-cursor, .cm-dropCursor': {
    borderLeftColor: 'var(--color-base-content)',
  },
  '.cm-gutters': {
    backgroundColor: 'var(--color-base-200)',
    borderRight: '1px solid var(--color-base-300)',
    color: 'color-mix(in oklab, var(--color-base-content) 45%, transparent)',
  },
  '.cm-activeLine, .cm-activeLineGutter': {
    backgroundColor:
      'color-mix(in oklab, var(--color-primary) 8%, transparent)',
  },
  '&.cm-focused .cm-selectionBackground, .cm-selectionBackground, ::selection':
    {
      backgroundColor:
        'color-mix(in oklab, var(--color-primary) 25%, transparent)',
    },
});

const editorLanguage = new Compartment();

type EditorLanguage = { label: string; locale: Locale };

const zhPhrases = {
  Completions: '补全建议',
  'Selection deleted': '已删除选中文本',
  'Folded lines': '已折叠行',
  'Unfolded lines': '已展开行',
  to: '至',
  'folded code': '已折叠的代码',
  unfold: '展开',
  'Fold line': '折叠行',
  'Unfold line': '展开行',
  Diagnostics: '诊断',
  'No diagnostics': '没有诊断信息',
  close: '关闭',
  'Go to line': '跳转到行',
  go: '跳转',
  'current match': '当前匹配项',
  'on line': '所在行',
  'replaced $ matches': '已替换 $ 处匹配项',
  'replaced match on line $': '已替换第 $ 行的匹配项',
  Find: '查找',
  Replace: '替换',
  next: '下一处',
  previous: '上一处',
  all: '全部',
  'match case': '区分大小写',
  regexp: '正则表达式',
  'by word': '全字匹配',
  replace: '替换',
  'replace all': '全部替换',
  'Control character': '控制字符',
};

const localizedEditor = ({ label, locale }: EditorLanguage) => [
  EditorView.contentAttributes.of({ 'aria-label': label }),
  locale === 'zh' ? EditorState.phrases.of(zhPhrases) : [],
];

const saveKeymap = (onSave: () => void) =>
  keymap.of([
    {
      key: 'Mod-s',
      preventDefault: true,
      run: () => {
        onSave();

        return true;
      },
    },
  ]);

export type LuaEditorOptions = {
  parent: HTMLElement;
  code: string;
  language: EditorLanguage;
  onChange: (code: string) => void;
  onSave: () => void;
};

export const createLuaEditor = (options: LuaEditorOptions) => {
  let language = options.language;
  const extensions = [
    saveKeymap(options.onSave),
    basicSetup,
    luaLanguage,
    editorTheme,
    syntaxHighlighting(themeHighlight),
    errorLine,
    editorLanguage.of(localizedEditor(language)),
    EditorView.lineWrapping,
    EditorView.updateListener.of((update) => {
      if (update.docChanged) options.onChange(update.state.doc.toString());
    }),
  ];
  const view = new EditorView({
    parent: options.parent,
    doc: options.code,
    extensions,
  });

  return {
    view,
    localize: (next: EditorLanguage) => {
      if (next.locale === language.locale) return;

      language = next;
      view.dispatch({
        effects: editorLanguage.reconfigure(localizedEditor(next)),
      });
    },
  };
};

export const highlightScriptError = (view: EditorView, message: string) => {
  const line = Number(/\bscript:(\d+):/.exec(message)?.[1]);
  if (!Number.isSafeInteger(line) || line < 1 || line > view.state.doc.lines) {
    view.dispatch({ effects: markErrorLine.of(null) });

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
