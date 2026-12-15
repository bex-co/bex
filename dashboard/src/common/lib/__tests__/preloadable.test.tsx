import { render, screen } from "@testing-library/react";
import { expect, it, vi } from "vitest";
import { createClientChunk } from "../preloadable";

it("recovers a mounted reader when the pending intent preload fails", async () => {
  let fail!: () => void;
  const pending = new Promise<never>((_, reject) => {
    fail = () => reject(new Error("network interrupted"));
  });
  const load = vi
    .fn(async () => () => <div>Loaded</div>)
    .mockReturnValueOnce(pending);
  const chunk = createClientChunk(load);
  const hover = chunk.preload();
  render(<chunk.Component fallback="Loading" />);
  expect(screen.getByText("Loading")).toBeInTheDocument();
  expect(load).toHaveBeenCalledOnce();
  fail();
  await hover;
  expect(await screen.findByText("Loaded")).toBeInTheDocument();
  expect(load).toHaveBeenCalledTimes(2);
});
