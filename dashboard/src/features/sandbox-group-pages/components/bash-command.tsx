import { memo, type ReactNode } from "react";
import bash from "highlight.js/lib/languages/bash";
import { createLowlight } from "lowlight";

const highlighter = createLowlight({ bash });

const tokenColors: Record<string, string> = {
  "hljs-built_in": "text-sky-700 dark:text-sky-300",
  "hljs-comment": "text-muted-foreground",
  "hljs-keyword": "text-violet-700 dark:text-violet-300",
  "hljs-literal": "text-amber-800 dark:text-amber-300",
  "hljs-meta": "text-muted-foreground",
  "hljs-number": "text-amber-800 dark:text-amber-300",
  "hljs-string": "text-emerald-700 dark:text-emerald-300",
  "hljs-variable": "text-violet-700 dark:text-violet-300",
};

type HighlightNodes = ReturnType<typeof highlighter.highlight>["children"];

function renderTokens(nodes: HighlightNodes): ReactNode[] {
  return nodes.map((node, index) => {
    if (node.type === "text") return node.value;
    if (node.type !== "element") return null;
    const tokens = node.properties.className;
    const colors = Array.isArray(tokens)
      ? tokens
          .map((token) => tokenColors[String(token)])
          .filter(Boolean)
          .join(" ")
      : undefined;
    return (
      <span key={index} className={colors}>
        {renderTokens(node.children)}
      </span>
    );
  });
}

export default memo(function BashCommand({ text }: { text: string }) {
  return renderTokens(highlighter.highlight("bash", text).children);
});
