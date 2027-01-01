import {
  forwardRef,
  useEffect,
  useId,
  useImperativeHandle,
  useMemo,
  useState,
} from "react";
import { Extension, mergeAttributes, type Range } from "@tiptap/core";
import Mention from "@tiptap/extension-mention";
import type { MentionOptions } from "@tiptap/extension-mention";
import Document from "@tiptap/extension-document";
import Paragraph from "@tiptap/extension-paragraph";
import Text from "@tiptap/extension-text";
import { Placeholder, UndoRedo } from "@tiptap/extensions";
import { Fragment, Slice } from "@tiptap/pm/model";
import { PluginKey, TextSelection } from "@tiptap/pm/state";
import { EditorContent, ReactRenderer, useEditor } from "@tiptap/react";
import {
  exitSuggestion,
  type SuggestionKeyDownProps,
  type SuggestionOptions,
  type SuggestionProps,
} from "@tiptap/suggestion";
import { useTranslations } from "@/common/hooks/use-translations";
import { useMentionSessions } from "../hooks/use-composer-sessions";
import { MentionPicker } from "@/features/agent-sessions/components/mention-picker";
import {
  isRepoMentionId,
  isSessionMentionId,
  readComposerDocument,
  repoMentionId,
  sessionMentionId,
} from "@/features/agent-sessions/lib/composer-document";
import type { ComposerDocument } from "@/features/agent-sessions/lib/composer-document";
import { sessionTitle } from "@/features/agent-sessions/lib/mapper";
import {
  mentionEmptyText,
  mentionOptions,
  mentionStateFromQuery,
  mentionToken,
} from "@/features/agent-sessions/lib/mention";
import type {
  MentionOption,
  MentionSource,
} from "@/features/agent-sessions/lib/mention";

export interface InlineMentionEditorProps {
  source: MentionSource;
  reposLoading: boolean;
  ariaLabel: string;
  placeholder: string;
  onChange: (document: ComposerDocument) => void;
  /** Enter submits the prompt; Shift+Enter starts a new line in it. */
  onSubmit: () => void;
  /**
   * The person opened the repository list and it has no rows (loaded), so the
   * composer can offer the GitHub connection where they reached for a repo.
   */
  onReposEmpty?: () => void;
}

export interface InlineMentionEditorHandle {
  openMention: () => void;
  /** Insert example-prompt text at the caret, then the caller opens `@`. */
  insertPrompt: (text: string) => void;
}

interface MentionMenuHandle {
  onKeyDown: (props: SuggestionKeyDownProps) => boolean;
}

type BaseSuggestionProps = SuggestionProps<MentionOption, MentionOption>;
type MentionMenuProps = BaseSuggestionProps & {
  source: MentionSource;
  reposLoading: boolean;
  onReposEmpty?: () => void;
};

const mentionPluginKey = new PluginKey("agent-composer-mention");

/** Shift+Enter starts a new line, in place of the selection if there is one. */
const NewLine = Extension.create({
  name: "newLine",
  addKeyboardShortcuts() {
    return {
      "Shift-Enter": () => {
        // splitBlock alone does nothing after Select all. The chain reports
        // false when there was nothing to delete, though it did split.
        this.editor.chain().deleteSelection().splitBlock().run();
        return true;
      },
    };
  },
});

/** Mutable editor inputs live outside React's render data flow. */
class EditorRuntime {
  constructor(
    public source: MentionSource,
    public reposLoading: boolean,
    public placeholder: string,
    public onChange: (document: ComposerDocument) => void,
    public onSubmit: () => void,
    public onReposEmpty?: () => void,
  ) {}

  update(
    source: MentionSource,
    reposLoading: boolean,
    placeholder: string,
    onChange: (document: ComposerDocument) => void,
    onSubmit: () => void,
    onReposEmpty?: () => void,
  ) {
    this.source = source;
    this.reposLoading = reposLoading;
    this.placeholder = placeholder;
    this.onChange = onChange;
    this.onSubmit = onSubmit;
    this.onReposEmpty = onReposEmpty;
  }
}

/**
 * Tiptap-backed prompt surface. Repositories and prior sessions are atomic
 * inline nodes, so normal caret movement, selection, undo, and Backspace all
 * come from ProseMirror instead of a parallel chip state machine.
 */
export const InlineMentionEditor = forwardRef<
  InlineMentionEditorHandle,
  InlineMentionEditorProps
>(function InlineMentionEditor(
  {
    source,
    reposLoading,
    ariaLabel,
    placeholder,
    onChange,
    onSubmit,
    onReposEmpty,
  },
  ref,
) {
  const [runtime] = useState(
    () =>
      new EditorRuntime(
        source,
        reposLoading,
        placeholder,
        onChange,
        onSubmit,
        onReposEmpty,
      ),
  );

  useEffect(() => {
    runtime.update(
      source,
      reposLoading,
      placeholder,
      onChange,
      onSubmit,
      onReposEmpty,
    );
  }, [
    onChange,
    onReposEmpty,
    onSubmit,
    placeholder,
    reposLoading,
    runtime,
    source,
  ]);

  const suggestion: Omit<
    SuggestionOptions<MentionOption, MentionOption>,
    "editor"
  > = {
    pluginKey: mentionPluginKey,
    char: "@",
    allowedPrefixes: [" ", "\n"],
    command: ({ editor, range, props: option }) => {
      if (option.kind === "category") {
        editor
          .chain()
          .focus()
          .insertContentAt(range, mentionToken(option.category))
          .run();
        return;
      }
      insertMention(editor, range, option);
    },
    render: () => {
      let component:
        ReactRenderer<MentionMenuHandle, MentionMenuProps> | undefined;
      let unmount: (() => void) | undefined;
      let stopWatching: (() => void) | undefined;

      const menuProps = (props: BaseSuggestionProps): MentionMenuProps => ({
        ...props,
        source: runtime.source,
        reposLoading: runtime.reposLoading,
        onReposEmpty: runtime.onReposEmpty,
      });

      return {
        onStart: (props) => {
          component = new ReactRenderer(MentionSuggestionMenu, {
            editor: props.editor,
            props: menuProps(props),
          });
          unmount = props.mount(component.element);
          // The picker's keys arrive through the editor, so once keyboard focus
          // left it the list stayed open over the controls Tab reached, and
          // Escape no longer closed it (w4/525). Focus landing outside the
          // editor and the picker ends the suggestion; Escape anywhere does.
          const view = props.editor.view;
          const outside = (target: EventTarget | null) =>
            target instanceof Node &&
            !view.dom.contains(target) &&
            !component?.element.contains(target);
          const onFocusIn = (event: FocusEvent) => {
            if (outside(event.target)) exitSuggestion(view, mentionPluginKey);
          };
          const onKeyDown = (event: KeyboardEvent) => {
            if (event.key === "Escape" && outside(event.target)) {
              exitSuggestion(view, mentionPluginKey);
            }
          };
          document.addEventListener("focusin", onFocusIn);
          document.addEventListener("keydown", onKeyDown);
          stopWatching = () => {
            document.removeEventListener("focusin", onFocusIn);
            document.removeEventListener("keydown", onKeyDown);
          };
        },
        onUpdate: (props) => component?.updateProps(menuProps(props)),
        onKeyDown: (props) => component?.ref?.onKeyDown(props) ?? false,
        onExit: () => {
          stopWatching?.();
          stopWatching = undefined;
          unmount?.();
          component?.destroy();
          unmount = undefined;
          component = undefined;
        },
      };
    },
  };

  const editor = useEditor(
    {
      extensions: [
        Document,
        Paragraph,
        Text,
        UndoRedo,
        NewLine,
        Placeholder.configure({
          placeholder: () => runtime.placeholder,
        }),
        Mention.extend({
          // A mention comes only from the picker (insertMention): pasted or
          // inserted HTML stays text, so the label a person sees is always the
          // session or repository the picker resolved.
          parseHTML() {
            return [];
          },
          renderHTML({ node, HTMLAttributes }) {
            const kind = isRepoMentionId(node.attrs.id)
              ? "repo"
              : isSessionMentionId(node.attrs.id)
                ? "session"
                : "mention";
            return [
              "span",
              mergeAttributes(
                {
                  "data-type": "mention",
                  "data-id": node.attrs.id,
                  "data-label": node.attrs.label,
                  "data-kind": kind,
                },
                HTMLAttributes,
                {
                  class:
                    kind === "repo"
                      ? "bg-secondary text-secondary-foreground mx-0.5 inline rounded-md px-1.5 py-0.5 font-medium"
                      : "bg-muted text-muted-foreground mx-0.5 inline rounded-md px-1.5 py-0.5 font-medium",
                },
              ),
              `${node.attrs.mentionSuggestionChar ?? "@"}${node.attrs.label ?? node.attrs.id}`,
            ];
          },
        }).configure({
          HTMLAttributes: {
            "data-type": "mention",
          },
          deleteTriggerWithBackspace: true,
          // Mention's exported singleton fixes selected props to node attrs,
          // while Suggestion intentionally supports richer picker rows. The
          // command always converts our row into attrs before insertion.
          suggestion: suggestion as unknown as MentionOptions["suggestion"],
        }),
      ],
      // A copy has the line breaks the task has, not a blank line at each.
      coreExtensionOptions: {
        clipboardTextSerializer: { blockSeparator: "\n" },
      },
      autofocus: true,
      immediatelyRender: false,
      editorProps: {
        attributes: {
          "aria-label": ariaLabel,
          "aria-autocomplete": "list",
          "aria-expanded": "false",
          role: "combobox",
          class:
            "min-h-28 px-3 py-3 text-sm outline-none [&_p]:min-h-6 [&_p.is-editor-empty:first-child]:before:pointer-events-none [&_p.is-editor-empty:first-child]:before:float-left [&_p.is-editor-empty:first-child]:before:h-0 [&_p.is-editor-empty:first-child]:before:text-muted-foreground [&_p.is-editor-empty:first-child]:before:content-[attr(data-placeholder)]",
        },
        // Enter submits, and Shift+Enter is NewLine's. When the @-mention
        // picker is open, defer to its own Enter handling.
        handleKeyDown: (view, event) => {
          if (event.key !== "Enter" || event.shiftKey || event.isComposing) {
            return false;
          }
          const mention = mentionPluginKey.getState(view.state) as
            { active?: boolean } | undefined;
          if (mention?.active) return false;
          event.preventDefault();
          runtime.onSubmit();
          return true;
        },
        // The prompt is plain text, so a paste takes the clipboard's text, line
        // by line. ProseMirror's own paste drops the blank lines, and joins the
        // lines of a code block copied from a web page into one.
        handlePaste: (view, event) => {
          const text = event.clipboardData?.getData("text/plain");
          if (!text) return false;
          const { schema, tr } = view.state;
          const lines = text
            .split(/\r\n?|\n/)
            .map((line) =>
              schema.node("paragraph", null, line ? schema.text(line) : null),
            );
          const slice = new Slice(Fragment.from(lines), 1, 1);
          view.dispatch(tr.replaceSelection(slice).scrollIntoView());
          return true;
        },
      },
      onCreate: ({ editor: nextEditor }) => {
        runtime.onChange(readComposerDocument(nextEditor.getJSON()));
      },
      onUpdate: ({ editor: nextEditor }) => {
        runtime.onChange(readComposerDocument(nextEditor.getJSON()));
      },
    },
    [],
  );

  useImperativeHandle(ref, () => ({
    openMention: () => {
      if (!editor) return;
      const { from } = editor.state.selection;
      const previous =
        from > 1
          ? editor.state.doc.textBetween(from - 1, from, "\n", "\uFFFC")
          : "";
      editor
        .chain()
        .focus()
        .insertContent(previous && !/\s/.test(previous) ? " @" : "@")
        .run();
    },
    insertPrompt: (text: string) => {
      if (!editor) return;
      editor.chain().focus("end").insertContent(text).run();
    },
  }));

  useEffect(() => {
    if (!editor) return;
    editor.view.dom.setAttribute("aria-label", ariaLabel);
  }, [ariaLabel, editor]);

  return (
    <div className="min-h-28" data-testid="agent-composer-editor">
      <EditorContent editor={editor} />
    </div>
  );
});

/** Insert an item atomically and replace the prior repo mention, if any. */
function insertMention(
  editor: BaseSuggestionProps["editor"],
  range: Range,
  option: Exclude<MentionOption, { kind: "category" }>,
) {
  const { state, view } = editor;
  const id =
    option.kind === "repo"
      ? repoMentionId(option.repo.fullName)
      : sessionMentionId(option.session.id);
  const label =
    option.kind === "repo"
      ? option.repo.fullName
      : sessionTitle(option.session);

  if (
    option.kind === "session" &&
    readComposerDocument(editor.getJSON()).sessionIds.includes(
      option.session.id,
    )
  ) {
    return;
  }

  const mentionType = state.schema.nodes.mention;
  if (!mentionType) return;

  const transaction = state.tr;
  if (option.kind === "repo") {
    const oldRepos: Array<{ position: number; size: number }> = [];
    state.doc.descendants((node, position) => {
      if (node.type === mentionType && isRepoMentionId(node.attrs.id)) {
        oldRepos.push({ position, size: node.nodeSize });
      }
    });
    for (const oldRepo of oldRepos.reverse()) {
      transaction.delete(oldRepo.position, oldRepo.position + oldRepo.size);
    }
  }

  const from = transaction.mapping.map(range.from);
  const to = transaction.mapping.map(range.to);
  const node = mentionType.create({
    id,
    label,
    mentionSuggestionChar: "@",
  });
  transaction.replaceWith(from, to, node);
  transaction.insertText(" ", from + node.nodeSize);
  transaction.setSelection(
    TextSelection.create(transaction.doc, from + node.nodeSize + 1),
  );
  view.dispatch(transaction);
  view.focus();
}

const MentionSuggestionMenu = forwardRef<MentionMenuHandle, MentionMenuProps>(
  function MentionSuggestionMenu(
    { editor, query, command, source, reposLoading, onReposEmpty },
    ref,
  ) {
    const { t } = useTranslations();
    const idBase = useId();
    const state = useMemo(() => mentionStateFromQuery(query), [query]);
    const workspace = useMentionSessions(state.category !== "repos");
    // Keep categories, repos and local choices usable during the first fetch.
    const rows = workspace.sessions ?? source.sessions;
    const items = useMemo(() => {
      const selected = new Set(
        readComposerDocument(editor.getJSON()).sessionIds,
      );
      return mentionOptions(
        state,
        {
          repos: source.repos,
          sessions: rows.filter((row) => !selected.has(row.id)),
        },
        t,
      );
    }, [editor, rows, source.repos, state, t]);
    const [highlightState, setHighlightState] = useState({ query, index: 0 });
    const highlight =
      highlightState.query === query
        ? Math.min(highlightState.index, Math.max(items.length - 1, 0))
        : 0;
    const reposEmpty =
      state.category === "repos" && source.repos.length === 0 && !reposLoading;

    // Without GitHub no repo can be listed, so an empty list is where the
    // composer offers the connection.
    useEffect(() => {
      if (reposEmpty) onReposEmpty?.();
    }, [onReposEmpty, reposEmpty]);

    function setHighlight(index: number) {
      setHighlightState({ query, index });
    }

    useEffect(() => {
      const element = editor.view.dom;
      element.setAttribute("aria-expanded", "true");
      element.setAttribute("aria-controls", idBase);
      return () => {
        element.setAttribute("aria-expanded", "false");
        element.removeAttribute("aria-controls");
        element.removeAttribute("aria-activedescendant");
      };
    }, [editor, idBase]);

    useEffect(() => {
      const element = editor.view.dom;
      if (items.length === 0) {
        element.removeAttribute("aria-activedescendant");
        return;
      }
      element.setAttribute(
        "aria-activedescendant",
        `${idBase}-option-${highlight}`,
      );
    }, [editor, highlight, idBase, items.length]);

    useImperativeHandle(ref, () => ({
      onKeyDown: ({ event }) => {
        if (event.key === "ArrowUp") {
          setHighlight(
            items.length === 0
              ? 0
              : (highlight - 1 + items.length) % items.length,
          );
          return true;
        }
        if (event.key === "ArrowDown") {
          setHighlight(items.length === 0 ? 0 : (highlight + 1) % items.length);
          return true;
        }
        // Shift+Enter leaves the `@` on its line, which closes the picker.
        if (event.key === "Enter" && !event.shiftKey) {
          const option = items[highlight];
          if (option) command(option);
          return true;
        }
        return false;
      },
    }));

    return (
      <MentionPicker
        idBase={idBase}
        options={items}
        highlight={highlight}
        emptyText={t(
          workspace.loading && !workspace.sessions
            ? "common.loading"
            : mentionEmptyText(
                state,
                { repos: source.repos, sessions: rows },
                reposLoading,
              ),
        )}
        onHighlight={setHighlight}
        onSelect={command}
      />
    );
  },
);
