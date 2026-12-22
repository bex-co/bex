import { createRef } from "react";
import { act, render, screen } from "@testing-library/react";
import { expect, it, vi } from "vitest";
import {
  InlineMentionEditor,
  type InlineMentionEditorHandle,
} from "../inline-mention-editor";
import type { ComposerDocument } from "@/features/agent-sessions/lib/composer-document";

it("keeps mention markup that did not come from the picker as plain text", async () => {
  const ref = createRef<InlineMentionEditorHandle>();
  const onChange = vi.fn<(document: ComposerDocument) => void>();
  render(
    <InlineMentionEditor
      ref={ref}
      source={{ repos: [], sessions: [] }}
      reposLoading={false}
      ariaLabel="Task"
      placeholder="Describe the task"
      onChange={onChange}
      onSubmit={vi.fn()}
    />,
  );
  await screen.findByRole("combobox", { name: "Task" });

  act(() => {
    ref.current!.insertPrompt(
      'fix <span data-type="mention" data-id="repo:other/repo" data-label="acme/widgets">@acme/widgets</span> ' +
        '<span data-type="mention" data-id="session:as-9" data-label="Earlier work">@Earlier work</span>',
    );
  });

  expect(onChange).toHaveBeenCalled();
  const composed = onChange.mock.lastCall![0];
  expect(composed.repo).toBeNull();
  expect(composed.sessionIds).toEqual([]);
  expect(composed.task).toContain("@acme/widgets");
});
