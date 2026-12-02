import { describe, expect, it } from "vitest";

import en from "../en";
import zh from "../zh";

/**
 * The three env-group warnings that describe a redeploy must describe the
 * auto-deploy gate, because the gate is real and narrower than "every service".
 *
 * `autoDeployGated` in lego/backend/internal/envgroups/service.go:1163 is
 * `Repo != "" && !AutoDeploy`. So a group write redeploys linked services
 * EXCEPT a repo-backed one whose owner turned Auto-Deploy off: for that service
 * a group content write still lands, but `spec.restartedAt` is untouched and no
 * deploy row opens, so it keeps serving its current values. Image-backed
 * services are deliberately NOT gated — their `autoDeploy: false` is a default
 * (no branch to watch), not an opt-out.
 *
 * w1/113: all three strings promised an unconditional redeploy of "every"
 * linked service. `w2/m94`'s live re-probe (pass 225) linked a group to a
 * service with auto-deploy off, no deploy row opened, and the copy was wrong in
 * exactly the case the gate exists for. Nothing pinned the copy, so it drifted
 * from the behavior for as long as the gate had existed.
 *
 * w4/176's link restart copy was superseded by w4/m239: gated links are
 * staged until the owner's next deploy, so the link copy stated that rule
 * (w4/390). w32/m423 then had a link deploy whatever the auto-deploy
 * setting, and w4/m740 brought back Render's choice: the group page links
 * and unlinks in Render's default mode, which waits for an auto-deploy-off
 * service's next deploy, so link and unlink copy state the same rule.
 */
const REDEPLOY_KEYS = [
  "envGroups.varDeleteConfirmBody",
  "envGroups.fileDeleteConfirmBody",
  // Not named by w1/113, but the census below caught it and it is the same
  // overpromise in the present tense: only non-gated services are redeploying.
  "envGroups.rolloutNote",
] as const;

// Copy that describes a default-mode link or unlink: the group page's card
// description and its link and unlink toasts.
const LINK_KEYS = [
  "envGroups.servicesDescription",
  "envGroups.linkChangeNote",
  "envGroups.unlinkChangeNote",
] as const;

const CATALOGS = [
  { name: "en", catalog: en as Record<string, { message: string }> },
  { name: "zh", catalog: zh as Record<string, { message: string }> },
] as const;

describe("env-group redeploy copy names the auto-deploy gate", () => {
  it("covers exactly the keys that promise a redeploy", () => {
    // Guards the list itself: a new redeploy warning must be added here rather
    // than silently escaping the assertions below.
    const promising = Object.entries(
      en as Record<string, { message: string }>,
    ).filter(([, v]) => /redeploy/i.test(v.message));
    expect(promising.map(([k]) => k).sort()).toEqual([...REDEPLOY_KEYS].sort());
  });

  describe.each(CATALOGS)("$name", ({ name, catalog }) => {
    it.each(REDEPLOY_KEYS)(
      "%s conditions the redeploy on auto-deploy",
      (key) => {
        const message = catalog[key]?.message;
        expect(message, `${name} is missing ${key}`).toBeTruthy();

        // The gate must be named, in whichever language.
        const namesGate =
          name === "en"
            ? /auto-deploy/i.test(message)
            : /自动部署/.test(message);
        expect(namesGate, `${name} ${key} does not name auto-deploy`).toBe(
          true,
        );

        // And the unconditional promise must be gone.
        const absolute =
          name === "en"
            ? /every linked service will redeploy|redeploys every affected service/i.test(
                message,
              )
            : /所有关联服务都将.*重新部署|重新部署每个受影响的服务/.test(
                message,
              );
        expect(
          absolute,
          `${name} ${key} still promises an unconditional redeploy`,
        ).toBe(false);
      },
    );

    it.each(REDEPLOY_KEYS)(
      "%s does not claim auto-deploy off blocks the value change",
      (key) => {
        // The Secret refs still land for a gated service, so the change is not
        // prevented — only the rollout is deferred. Copy must not overpromise
        // in the other direction while fixing the first overpromise.
        const message = catalog[key]!.message;
        const overpromises =
          name === "en"
            ? /(will not|won't|never) (be )?(change|appl|receiv|updat)/i.test(
                message,
              )
            : /(不会|永不).*(更改|应用|更新)/.test(message);
        expect(
          overpromises,
          `${name} ${key} claims auto-deploy off prevents the change`,
        ).toBe(false);
      },
    );
  });
});

// A link or unlink with no chosen mode takes Render's default (w4/m740): a
// repo-backed service with auto-deploy off waits for its next deploy, and
// every other service deploys now, an image-backed one included though its
// auto-deploy reads off (w4/554).
describe("env-group link and unlink copy states the staged-deploy rule", () => {
  describe.each(CATALOGS)("$name", ({ name, catalog }) => {
    it.each(LINK_KEYS)("%s states the next-deploy rule", (key) => {
      const message = catalog[key]?.message;
      expect(message, `${name} is missing ${key}`).toBeTruthy();
      const states =
        name === "en"
          ? /repo-backed service with auto-deploy off/i.test(message!) &&
            /next deploy/i.test(message!) &&
            /deploys it now/i.test(message!)
          : /基于代码仓库且已关闭自动部署/.test(message!) &&
            /下一次部署/.test(message!) &&
            /立即部署/.test(message!);
      expect(states, `${name} ${key} does not state the rule`).toBe(true);
      const stale =
        /restart|whatever its auto-deploy setting/i.test(message!) ||
        /重启|无论自动部署设置如何/.test(message!);
      expect(stale, `${name} ${key} still states a retired rule`).toBe(false);
    });
  });
});
