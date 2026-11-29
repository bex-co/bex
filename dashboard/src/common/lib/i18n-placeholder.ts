import { Fragment, createElement, type ReactNode } from "react";

/**
 * Stands in for one placeholder's value while translating, so splitting the
 * result on it recovers the translated words around the value whatever the
 * language's word order — and the caller can style the value between them.
 * Never collides with real phrase text.
 */
export const PLACEHOLDER_SENTINEL = "\u0000";

/** A translation made with `PLACEHOLDER_SENTINEL` as one value, split into
 *  the text before and after it. */
export function aroundPlaceholder(translated: string): [string, string] {
  const [before = "", after = ""] = translated.split(PLACEHOLDER_SENTINEL);
  return [before, after];
}

/**
 * A translated sentence with a node in the place of each named placeholder, in
 * whatever order the language puts them. `translate` gets the values to pass
 * to `t` for them.
 */
export function withNodes(
  nodes: Record<string, ReactNode>,
  translate: (values: Record<string, string>) => string,
): ReactNode[] {
  const marked = translate(
    Object.fromEntries(
      Object.keys(nodes).map((name) => [
        name,
        `${PLACEHOLDER_SENTINEL}${name}${PLACEHOLDER_SENTINEL}`,
      ]),
    ),
  );
  // The text between two sentinels, every second part, is a node's name.
  return marked
    .split(PLACEHOLDER_SENTINEL)
    .map((part, index) =>
      createElement(Fragment, { key: index }, index % 2 ? nodes[part] : part),
    );
}
