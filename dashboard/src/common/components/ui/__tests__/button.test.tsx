import { describe, it, expect } from "vitest";
import { render, screen } from "@testing-library/react";
import { Button } from "../button";

describe("Button", () => {
  it("should render button with children", () => {
    render(<Button>Click me</Button>);
    expect(screen.getByRole("button")).toBeInTheDocument();
    expect(screen.getByText("Click me")).toBeInTheDocument();
  });

  it("should not be disabled by default", () => {
    render(<Button>Click me</Button>);
    expect(screen.getByRole("button")).not.toBeDisabled();
  });

  it("should be disabled when disabled prop is true", () => {
    render(<Button disabled>Click me</Button>);
    expect(screen.getByRole("button")).toBeDisabled();
  });

  it("should show spinner and hide children text when loading is true", () => {
    render(<Button loading>Submit</Button>);
    const button = screen.getByRole("button");
    expect(button).toBeDisabled();
    const invisibleSpan = button.querySelector("span.invisible");
    expect(invisibleSpan).toBeInTheDocument();
    expect(invisibleSpan?.textContent).toBe("Submit");
    const spinner = button.querySelector("span.animate-spin");
    expect(spinner).toBeInTheDocument();
  });

  it("should have relative positioning class when loading", () => {
    render(<Button loading>Submit</Button>);
    const button = screen.getByRole("button");
    expect(button).toHaveClass("relative");
  });

  it("should not show spinner when loading is false", () => {
    render(<Button loading={false}>Submit</Button>);
    const button = screen.getByRole("button");
    expect(button).not.toBeDisabled();
    expect(button.querySelector("span.animate-spin")).not.toBeInTheDocument();
    expect(screen.getByText("Submit")).toBeInTheDocument();
  });

  it("should be disabled when loading is true even without disabled prop", () => {
    render(<Button loading>Submit</Button>);
    expect(screen.getByRole("button")).toBeDisabled();
  });

  // w3-routine/351: in a form, HTML's own default would submit it.
  it("submits a form only when it says so, and leaves a link's tag alone", () => {
    render(
      <>
        <Button>Add</Button>
        <Button type="submit">Save</Button>
        <Button asChild>
          <a href="/docs">Docs</a>
        </Button>
      </>,
    );
    expect(screen.getByText("Add")).toHaveAttribute("type", "button");
    expect(screen.getByText("Save")).toHaveAttribute("type", "submit");
    expect(screen.getByText("Docs")).not.toHaveAttribute("type");
  });

  it("should apply custom className", () => {
    render(<Button className="custom-class">Click me</Button>);
    expect(screen.getByRole("button")).toHaveClass("custom-class");
  });

  // w6/488: a label wider than its card wraps instead of running past the
  // edge, and one that fits keeps its size's height.
  it.each([
    ["default", "h-9", "min-h-9"],
    ["sm", "h-8", "min-h-8"],
    ["lg", "h-10", "min-h-10"],
  ] as const)("wraps its label at size %s only on request", (size, h, minH) => {
    const { rerender } = render(<Button size={size}>Click me</Button>);
    const button = screen.getByRole("button");
    expect(button).toHaveClass("whitespace-nowrap", "shrink-0", h);

    rerender(
      <Button size={size} wrap>
        Click me
      </Button>,
    );
    expect(button).toHaveClass("whitespace-normal", "shrink", "h-auto", minH);
    expect(button).not.toHaveClass("whitespace-nowrap");
    expect(button).not.toHaveClass("shrink-0");
    expect(button).not.toHaveClass(h);
    expect(button).not.toHaveAttribute("wrap");
  });

  it("should render with variant styles", () => {
    render(<Button variant="outline">Click me</Button>);
    const button = screen.getByRole("button");
    expect(button).toHaveClass("border");
  });
});
