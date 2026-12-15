import { describe, expect, it } from "vitest";
import { render, screen } from "@testing-library/react";
import { SupportLink } from "@/common/components/support-link";
import { withSupport } from "@/common/lib/with-support";
import { SUPPORT_CONTACT_URL, supportMailto } from "@/common/lib/support";

describe("supportMailto", () => {
  it("is bex's support contact without a subject or body", () => {
    expect(SUPPORT_CONTACT_URL).toBe("mailto:support@bex.co");
    expect(supportMailto()).toBe(SUPPORT_CONTACT_URL);
    expect(supportMailto({ subject: "", body: "" })).toBe(SUPPORT_CONTACT_URL);
  });

  it("encodes a subject and a multi-line body so a mail client reads them whole", () => {
    const href = supportMailto({
      subject: "Enable logical replication for dpg-1 & dpg-2",
      body: "Line one: a b\nLine two? 100%\n",
    });
    expect(href).toBe(
      "mailto:support@bex.co?subject=Enable%20logical%20replication%20for%20dpg-1%20%26%20dpg-2&body=Line%20one%3A%20a%20b%0ALine%20two%3F%20100%25%0A",
    );
    const query = new URL(href).searchParams;
    expect(query.get("subject")).toBe(
      "Enable logical replication for dpg-1 & dpg-2",
    );
    expect(query.get("body")).toBe("Line one: a b\nLine two? 100%\n");
  });

  it("writes only the field it has", () => {
    expect(supportMailto({ subject: "Hi" })).toBe(
      "mailto:support@bex.co?subject=Hi",
    );
    expect(supportMailto({ body: "Hi" })).toBe("mailto:support@bex.co?body=Hi");
  });
});

describe("SupportLink", () => {
  it("is a link to support, worded for mid-sentence or sentence-initial use", () => {
    render(
      <>
        <SupportLink />
        <SupportLink sentence />
      </>,
    );
    expect(
      screen.getByRole("link", { name: "contact support" }),
    ).toHaveAttribute("href", SUPPORT_CONTACT_URL);
    expect(
      screen.getByRole("link", { name: "Contact support" }),
    ).toHaveAttribute("href", SUPPORT_CONTACT_URL);
  });

  it("carries the subject and body it is given", () => {
    render(<SupportLink subject="Subj" body="Body" />);
    expect(screen.getByRole("link")).toHaveAttribute(
      "href",
      "mailto:support@bex.co?subject=Subj&body=Body",
    );
  });

  it("puts the link where a message's {support} stands", () => {
    const { container } = render(
      <p>
        {withSupport((values) => `If it persists, ${values.support}, please.`)}
      </p>,
    );
    expect(container).toHaveTextContent(
      "If it persists, contact support, please.",
    );
    expect(screen.getByRole("link")).toHaveTextContent("contact support");
  });
});
