import { afterEach, describe, expect, it, vi } from "vitest";
import { act, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { toast } from "sonner";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogTitle,
} from "@/common/components/ui/dialog";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetTitle,
} from "@/common/components/ui/sheet";
import { AppToaster } from "@/common/providers/app-toaster";

afterEach(() => {
  act(() => {
    toast.dismiss();
  });
});

describe("a toast over an open form", () => {
  it.each([
    ["dialog", Dialog, DialogContent, DialogTitle, DialogDescription],
    ["sheet", Sheet, SheetContent, SheetTitle, SheetDescription],
  ])(
    "closes by its × and leaves the %s open, which a press beside it closes",
    async (_, Root, Content, Title, Description) => {
      const onOpenChange = vi.fn();
      const user = userEvent.setup();
      render(
        <>
          <Root open onOpenChange={onOpenChange}>
            <Content>
              <Title>Add SSH key</Title>
              <Description>Paste a public key.</Description>
            </Content>
          </Root>
          <AppToaster />
        </>,
      );
      act(() => {
        toast.error("Couldn't add the key", { closeButton: true });
      });

      const message = await screen.findByText("Couldn't add the key");
      await user.click(message);
      await user.click(
        message.closest("li")!.querySelector("[data-close-button]")!,
      );
      await waitFor(() => expect(message).not.toBeInTheDocument());
      expect(onOpenChange).not.toHaveBeenCalled();

      await user.click(
        document.querySelector('[data-slot$="-overlay"]') as HTMLElement,
      );
      await waitFor(() => expect(onOpenChange).toHaveBeenCalledWith(false));
    },
  );
});
