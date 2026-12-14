import { useId, useState } from "react";
import { Loader2, UserPlus } from "lucide-react";
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/common/components/ui/dialog";
import { Button } from "@/common/components/ui/button";
import { Label } from "@/common/components/ui/label";
import { EmailChipsInput } from "@/common/components/email-chips-input";
import { useTranslations } from "@/common/hooks/use-translations";
import { useInviteOrganizationMember } from "@/features/organizations/hooks/use-organization-member-actions";
import { InviteErrorAlert } from "@/features/team/components/invite-error-alert";
import { useInviteAddresses } from "@/features/team/hooks/use-invite-addresses";

/**
 * An Owner invites people to the org by email (ADR115 D4: bex has no SSO, so
 * this is how a person enters the org besides a workspace invite), several at
 * once in Render's "Invite team members to <org>" (w10/m1105). Like Render's,
 * it has no role select: every invitee joins as a Member, and an Owner or a
 * Guest is made afterwards from the member's row menu (w10/072).
 */
export function InviteOrganizationMemberDialog({
  organizationId,
  organizationName,
}: {
  organizationId: string;
  organizationName: string;
}) {
  const { t } = useTranslations();
  const emailId = useId();
  const messageId = useId();
  const { invite, busy, problem, clearProblem } =
    useInviteOrganizationMember(organizationId);
  const [open, setOpen] = useState(false);
  const addresses = useInviteAddresses(clearProblem);

  const { malformed } = addresses;
  const message = malformed
    ? t("organizations.fieldEmailInvalid")
    : addresses.missing
      ? t("organizations.fieldEmailRequired")
      : problem?.at === "field"
        ? problem.message
        : null;

  async function submit() {
    if (busy) return;
    const all = addresses.take();
    if (!all) return;
    if ((await invite(all)) === "sent") {
      setOpen(false);
      addresses.reset();
    }
  }

  return (
    <Dialog
      open={open}
      onOpenChange={(next) => {
        setOpen(next);
        if (!next) addresses.reset();
      }}
    >
      <DialogTrigger asChild>
        <Button variant="outline" size="sm">
          <UserPlus />
          {t("organizations.invite")}
        </Button>
      </DialogTrigger>
      <DialogContent>
        <DialogHeader>
          <DialogTitle className="[overflow-wrap:anywhere]">
            {t("organizations.inviteTitle", {
              organization: organizationName,
            })}
          </DialogTitle>
          <DialogDescription>
            {t("organizations.inviteDescription")}
          </DialogDescription>
        </DialogHeader>
        <form
          className="min-w-0 space-y-4"
          onSubmit={(event) => {
            event.preventDefault();
            void submit();
          }}
        >
          <div className="space-y-2">
            <Label htmlFor={emailId}>{t("organizations.fieldEmail")}</Label>
            <EmailChipsInput
              id={emailId}
              emails={addresses.emails}
              onEmailsChange={addresses.onEmailsChange}
              draft={addresses.draft}
              onDraftChange={addresses.onDraftChange}
              placeholder={t("organizations.fieldEmailPlaceholder")}
              invalid={message !== null}
              describedBy={message ? messageId : undefined}
            />
            {message ? (
              <p
                id={messageId}
                role={malformed ? undefined : "alert"}
                className="text-sm text-destructive"
              >
                {message}
              </p>
            ) : null}
          </div>
          {problem?.at === "alert" ? (
            <InviteErrorAlert
              title={t("organizations.inviteErrorTitle")}
              lines={problem.lines}
            />
          ) : null}
          <DialogFooter>
            <DialogClose asChild>
              <Button type="button" variant="outline" disabled={busy}>
                {t("organizations.cancel")}
              </Button>
            </DialogClose>
            <Button type="submit" disabled={busy || malformed}>
              {busy ? <Loader2 className="animate-spin" /> : null}
              {t("organizations.inviteSubmit")}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
