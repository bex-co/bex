import { describe, expect, it } from "vitest";
import { render, screen } from "@testing-library/react";
import { RepoEmptyNotice } from "../repo-empty-notice";
import { toServiceView } from "@/features/services/lib/status";
import en from "@/features/services/locales/en";
import de from "@/features/services/locales/de";
import es from "@/features/services/locales/es";
import ja from "@/features/services/locales/ja";
import ko from "@/features/services/locales/ko";
import pt from "@/features/services/locales/pt";
import ru from "@/features/services/locales/ru";
import zh from "@/features/services/locales/zh";
import { extractMessages } from "@/i18n/extract-messages";

// w4/m995: Render's notice for a service whose Git repository has no commits.
describe("repo-empty notice", () => {
  it("says a web service has not been deployed", () => {
    render(<RepoEmptyNotice service={{ type: "web_service" }} />);
    expect(screen.getByRole("note")).toHaveTextContent(
      "Your service has not been deployed because the repository is empty. Make a commit before retrying.",
    );
  });

  it("says a cron job has not been run", () => {
    render(<RepoEmptyNotice service={{ type: "cron_job" }} />);
    expect(screen.getByRole("note")).toHaveTextContent(
      "Your cron job has not been run because the repository is empty. Make a commit before retrying.",
    );
  });

  it("reads the field off a Server node and treats a list node as not empty", () => {
    const base = { __typename: "Service", id: "srv-1", name: "web" } as never;
    expect(
      toServiceView({ ...(base as object), isGithubRepoEmpty: true } as never)
        .isGithubRepoEmpty,
    ).toBe(true);
    expect(toServiceView(base).isGithubRepoEmpty).toBe(false);
  });

  it("is translated in every locale", () => {
    const english = extractMessages(en);
    for (const catalog of [english, de, es, ja, ko, pt, ru, zh]) {
      for (const key of [
        "services.repoEmptyNoticeService",
        "services.repoEmptyNoticeCron",
        "services.deployRepoEmptyError",
      ] as const) {
        expect(catalog[key].length).toBeGreaterThan(0);
      }
    }
    expect(de["services.deployRepoEmptyError"]).not.toBe(
      english["services.deployRepoEmptyError"],
    );
  });
});
