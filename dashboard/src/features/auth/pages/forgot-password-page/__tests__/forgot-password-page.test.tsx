import type { ComponentType } from "react";
import { describe, expect, it, vi } from "vitest";
import { render, screen } from "@testing-library/react";
import { IntlProvider } from "react-intl";
import type { RecoveryFlow } from "@ory/client-fetch";
import {
  OryLocales,
  type OryFlowComponentOverrides,
  type OryMessageContentProps,
} from "@ory/elements-react";
import { SUBMIT_THROTTLED_MESSAGE_ID } from "@/common/lib/ory/submit-throttle";

// The page is useOryFlow + Ory Elements' <Recovery>; Vitest cannot load the
// theme, so the mock keeps the components map the page hands Ory.
const handed = vi.hoisted(() => ({
  components: null as OryFlowComponentOverrides | null,
}));
vi.mock("@ory/elements-react/theme", () => ({
  Recovery: ({ components }: { components: OryFlowComponentOverrides }) => {
    handed.components = components;
    return <div data-testid="ory-recovery" />;
  },
}));
vi.mock("@/common/hooks/use-ory-flow", () => ({
  useOryFlow: () =>
    ({ id: "f1", ui: { nodes: [], messages: [] } }) as unknown as RecoveryFlow,
}));
vi.mock("@tanstack/react-router", async (orig) => ({
  ...(await orig<typeof import("@tanstack/react-router")>()),
  useSearch: () => ({ flow: undefined }),
}));

import ForgotPasswordPage from "@/features/auth/pages/forgot-password-page";

describe("the forgot-password page (w7/m1091)", () => {
  it("shows the edge's refusal of a recovery submit in Render's words", () => {
    render(<ForgotPasswordPage />);
    expect(screen.getByTestId("ory-recovery")).toBeInTheDocument();
    // Ory's recovery card keeps its own look: only the logo goes, and the
    // messages are worded by the dashboard.
    expect(handed.components?.Card?.Logo).toBeDefined();
    const Content = handed.components?.Message
      ?.Content as ComponentType<OryMessageContentProps>;
    render(
      <IntlProvider locale="en" messages={OryLocales.en}>
        <Content
          message={{
            id: SUBMIT_THROTTLED_MESSAGE_ID,
            type: "error",
            text: "Too many attempts. Please try again in a few minutes.",
          }}
        />
      </IntlProvider>,
    );
    expect(
      screen.getByTestId(`ory/message/${SUBMIT_THROTTLED_MESSAGE_ID}`),
    ).toHaveTextContent(
      "Too many attempts. Please try again in a few minutes.",
    );
  });
});
