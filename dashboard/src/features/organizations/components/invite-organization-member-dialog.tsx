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
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/common/components/ui/select";
import { EmailChipsInput } from "@/common/components/email-chips-input";
import { useTranslations } from "@/common/hooks/use-translations";
import { useInviteOrganizationMember } from "@/features/organizations/hooks/use-organization-member-actions";
import {
  ORGANIZATION_INVITE_ROLES,
  ORGANIZATION_ROLE_LABEL_KEYS,
  type OrganizationRole,
} from "@/features/organizations/types";
import { InviteErrorAlert } from "@/features/team/components/invite-error-alert";
import { useInviteAddresses } from "@/features/team/hooks/use-invite-addresses";

/**
 * An Owner invites people to the org by email, as Owner or Member (ADR115 D4:
 * bex has no SSO, so this is how a person enters the org besides a workspace
 * invite), several at once in Render's "Invite team members to <org>"
 * (w10/m1105). A Guest is made by changing a person's role, not by invite.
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
  const roleId = useId();
  const messageId = useId();
  const { invite, busy, problem, clearProblem } =
    useInviteOrganizationMember(organizationId);
  const [open, setOpen] = useState(false);
  const addresses = useInviteAddresses(clearProblem);
  const [role, setRole] = useState<OrganizationRole>("MEMBER");

  const { malformed } = addresses;
  const message = malformed
    ? t("organizations.fieldEmailInvalid")
    : addresses.missing
      ? t("organizations.fieldEmailRequired")
      : problem?.at === "field"
        ? problem.message
        : null;

  function reset() {
    addresses.reset();
    setRole("MEMBER");
  }

  async function submit() {
    if (busy) return;
    const all = addresses.take();
    if (!all) return;
    if ((await invite(all, role)) === "sent") {
      setOpen(false);
      reset();
    }
  }

  return (
    <Dialog
      open={open}
      onOpenChange={(next) => {
        setOpen(next);
        if (!next) reset();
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
          <div className="space-y-2">
            <Label htmlFor={roleId}>{t("organizations.fieldRole")}</Label>
            <Select
              value={role}
              onValueChange={(value) => {
                setRole(value as OrganizationRole);
                clearProblem();
              }}
            >
              <SelectTrigger id={roleId} className="w-full">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {ORGANIZATION_INVITE_ROLES.map((option) => (
                  <SelectItem key={option} value={option}>
                    {t(ORGANIZATION_ROLE_LABEL_KEYS[option])}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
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
