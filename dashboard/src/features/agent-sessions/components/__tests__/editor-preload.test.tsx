import { renderToString } from "react-dom/server";
import { render, screen } from "@testing-library/react";
import { expect, it, vi } from "vitest";
import { mentionEditorChunk } from "../../lib/client-chunks";
import { InlineMentionEditor } from "../lazy-mention-editor";

it("uses the placeholder on the server and paints a warmed editor synchronously on navigation", async () => {
  const editor = (
    <InlineMentionEditor
      source={{ repos: [], sessions: [] }}
      reposLoading={false}
      ariaLabel="Task"
      placeholder="Starting editor"
      onChange={vi.fn()}
      onSubmit={vi.fn()}
    />
  );
  await mentionEditorChunk.preload();
  expect(renderToString(editor)).toContain("Starting editor");
  render(editor);
  expect(screen.queryByText("Starting editor")).toBeNull();
  expect(screen.getByRole("combobox", { name: "Task" })).toBeInTheDocument();
});
