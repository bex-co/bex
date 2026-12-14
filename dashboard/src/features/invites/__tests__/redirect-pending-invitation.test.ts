import { beforeEach, expect, it } from "vitest";
import { INVITE_TOKEN_STORAGE_KEY } from "@/common/lib/invite-token";
import { pendingInvitationDestination } from "../redirect-pending-invitation";
const TOKEN = "0123456789abcdef0123456789abcdef";
const entry = {
  authenticated: true,
  eligible: true,
  preload: false,
  pathname: "/workspace/settings",
};
beforeEach(() => {
  sessionStorage.clear();
  window.history.replaceState(null, "", "/workspace/settings");
});
// w10/m1115: a pending link's invite opens over the dashboard home.
it("sends a pending link to the dashboard home without consuming the bearer", () => {
  sessionStorage.setItem(INVITE_TOKEN_STORAGE_KEY, TOKEN);
  expect(pendingInvitationDestination(entry)).toBe("/");
  expect(sessionStorage.getItem(INVITE_TOKEN_STORAGE_KEY)).toBe(TOKEN);
});
it("leaves the dashboard home itself alone, so the dialog opens there", () => {
  sessionStorage.setItem(INVITE_TOKEN_STORAGE_KEY, TOKEN);
  expect(
    pendingInvitationDestination({ ...entry, pathname: "/" }),
  ).toBeUndefined();
  expect(sessionStorage.getItem(INVITE_TOKEN_STORAGE_KEY)).toBe(TOKEN);
});
it("does not interrupt ordinary dashboard loading", () => {
  expect(pendingInvitationDestination(entry)).toBeUndefined();
});
it.each([
  { ...entry, authenticated: false },
  { ...entry, eligible: false },
  { ...entry, preload: true },
])(
  "leaves authentication, the payment wall and preloading alone: %j",
  (context) => {
    window.history.replaceState(null, "", `/?invite=${TOKEN}`);
    expect(pendingInvitationDestination(context)).toBeUndefined();
    expect(window.location.search).toContain(TOKEN);
  },
);
it("stores and scrubs a legacy URL's bearer before redirecting", () => {
  window.history.replaceState(null, "", `/workspace/settings?invite=${TOKEN}`);
  expect(pendingInvitationDestination(entry)).toBe("/");
  expect(window.location.search).toBe("");
  expect(sessionStorage.getItem(INVITE_TOKEN_STORAGE_KEY)).toBe(TOKEN);
});
it("does not restore a stale invite after a malformed replacement", () => {
  sessionStorage.setItem(INVITE_TOKEN_STORAGE_KEY, TOKEN);
  window.history.replaceState(null, "", "/?invite=invalid");
  expect(pendingInvitationDestination(entry)).toBeUndefined();
  expect(sessionStorage.getItem(INVITE_TOKEN_STORAGE_KEY)).toBeNull();
});
