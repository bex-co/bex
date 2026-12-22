import { TextValuesTrans } from "@/i18n/text-values-trans";

const BOLD = { b: <strong className="break-words text-foreground" /> };

/** Render's sentence under the sign-up or sign-in title: "Sign up to join
 * <name>." / "Sign in to join <name>." */
export function JoinSentence({
  action,
  name,
}: {
  action: "signUp" | "signIn";
  name: string;
}) {
  return (
    <TextValuesTrans
      i18nKey={
        action === "signUp" ? "invites.signUpToJoin" : "invites.signInToJoin"
      }
      values={{ name }}
      components={BOLD}
    />
  );
}
