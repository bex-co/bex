import { describe, it, expect } from "vitest";
import { render, screen } from "@testing-library/react";
import {
  AlertDialog,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogTitle,
} from "@/common/components/ui/alert-dialog";

function renderContent(className?: string) {
  render(
    <AlertDialog open>
      <AlertDialogContent className={className}>
        <AlertDialogTitle>Delete thing?</AlertDialogTitle>
        <AlertDialogDescription>It cannot be undone.</AlertDialogDescription>
      </AlertDialogContent>
    </AlertDialog>,
  );
  return screen.getByRole("alertdialog");
}

describe("AlertDialogContent height cap (w35/017)", () => {
  it("stays inside the viewport and scrolls inside itself", () => {
    expect(renderContent()).toHaveClass("max-h-dvh", "overflow-y-auto");
  });

  it("lets a caller's own cap win", () => {
    const content = renderContent("max-h-[85dvh]");
    expect(content).toHaveClass("max-h-[85dvh]", "overflow-y-auto");
    expect(content).not.toHaveClass("max-h-dvh");
  });
});
