import { useId, useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import { ArrowUpRight, Loader2, UserPlus } from "lucide-react";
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
import {
  Alert,
  AlertTitle,
  AlertDescription,
} from "@/common/components/ui/alert";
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
import { useInviteAddresses } from "@/features/team/hooks/use-invite-addresses";
import { useInviteMember } from "@/features/team/hooks/use-invite-member";
import { InviteErrorAlert } from "@/features/team/components/invite-error-alert";
import { ROLES, type Role, type SeatUsage } from "@/features/team/types";
import { upgradePlanTarget } from "@/features/workspaces/lib/update-plan";

export interface InviteMemberDialogProps {
  workspaceId: string;
  /** The workspace's seats (w1/m33). On a limited plan (limit > 0), more
   *  addresses than seats left disable Send behind Render's seat-limit
   *  sentence and the upgrade CTA, before the server would refuse them. */
  seats?: SeatUsage | null;
  /** Called once any invite went out (the pending list refetches). */
  onInvited: () => void;
}

/** More addresses than the plan's seats left (a limit of 0 is unlimited). */
function exceedsSeats(seats: SeatUsage | null, adding: number): boolean {
  return seats != null && seats.limit > 0 && seats.used + adding > seats.limit;
}

/**
 * Render's "Invite team members" (w10/m1105): several addresses as chips and
 * one role. Every invitee is emailed and joins after clicking Join
 * (docs/ADR012-auth.md); when every address went out (or already had an
 * invite) the dialog says so, closes and the pending-invite list refreshes.
 * A partial send keeps the dialog open, names the addresses not invited, and
 * still refreshes the list.
 *
 * A plan refusal (the seat cap, or a role the plan doesn't offer) stays inline
 * with an upgrade CTA (w6/m15/t001) that opens Render's plan page on Pro
 * (w3/m708). The seat cap shows as soon as the chips outnumber the seats left.
 */
export function InviteMemberDialog({
  workspaceId,
  seats = null,
  onInvited,
}: InviteMemberDialogProps) {
  const { t } = useTranslations();
  const navigate = useNavigate();
  const emailId = useId();
  const roleId = useId();
  const fieldMessageId = useId();
  const planMessageId = useId();
  const { invite, busy, problem, clearProblem } = useInviteMember(workspaceId);

  const [open, setOpen] = useState(false);
  const addresses = useInviteAddresses(clearProblem);
  const [role, setRole] = useState<Role>("DEVELOPER");

  const { malformed } = addresses;
  const overSeats = exceedsSeats(seats, addresses.emails.length);
  const fieldMessage = malformed
    ? t("team.fieldEmailInvalid")
    : addresses.missing
      ? t("team.fieldEmailRequired")
      : problem?.at === "field"
        ? problem.message
        : null;
  const planWall = overSeats
    ? t("team.inviteSeatLimit")
    : problem?.at === "plan"
      ? problem.message
      : null;

  function reset() {
    addresses.reset();
    setRole("DEVELOPER");
  }

  async function submit() {
    if (busy) return;
    const all = addresses.take();
    if (!all || exceedsSeats(seats, all.length)) return;
    const result = await invite(all, role);
    if (result !== "failed") onInvited();
    if (result === "sent") {
      setOpen(false);
      reset();
    }
  }

  // The CTA leaves the invite behind, so close the dialog rather than stranding
  // it open behind the plan page.
  function handleUpgrade() {
    setOpen(false);
    reset();
    void navigate(upgradePlanTarget("pro"));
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
          <UserPlus /> {t("team.invite")}
        </Button>
      </DialogTrigger>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t("team.inviteTitle")}</DialogTitle>
          <DialogDescription>{t("team.inviteDescription")}</DialogDescription>
        </DialogHeader>
        <form
          className="min-w-0 space-y-4"
          onSubmit={(event) => {
            event.preventDefault();
            void submit();
          }}
        >
          <div className="space-y-2">
            <Label htmlFor={emailId}>{t("team.fieldEmail")}</Label>
            <EmailChipsInput
              id={emailId}
              emails={addresses.emails}
              onEmailsChange={addresses.onEmailsChange}
              draft={addresses.draft}
              onDraftChange={addresses.onDraftChange}
              placeholder={t("team.fieldEmailPlaceholder")}
              invalid={fieldMessage !== null || overSeats}
              describedBy={
                [
                  fieldMessage ? fieldMessageId : null,
                  planWall ? planMessageId : null,
                ]
                  .filter(Boolean)
                  .join(" ") || undefined
              }
            />
            {fieldMessage ? (
              <p
                id={fieldMessageId}
                role={malformed ? undefined : "alert"}
                className="text-sm text-destructive"
              >
                {fieldMessage}
              </p>
            ) : null}
          </div>
          {planWall ? (
            <Alert variant="destructive">
              <AlertTitle>{t("team.inviteErrorPlanTitle")}</AlertTitle>
              <AlertDescription className="flex flex-col items-start gap-2">
                <span id={planMessageId}>{planWall}</span>
                <Button
                  type="button"
                  variant="link"
                  className="h-auto p-0"
                  onClick={handleUpgrade}
                >
                  {t("team.inviteErrorPlanCta")}
                  <ArrowUpRight />
                </Button>
              </AlertDescription>
            </Alert>
          ) : null}
          <div className="space-y-2">
            <Label htmlFor={roleId}>{t("team.fieldRole")}</Label>
            <Select
              value={role}
              onValueChange={(value) => {
                setRole(value as Role);
                clearProblem();
              }}
            >
              <SelectTrigger id={roleId} className="w-full">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {ROLES.map((r) => (
                  <SelectItem key={r} value={r}>
                    {t(`team.role.${r}`)}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
          {problem?.at === "alert" ? (
            <InviteErrorAlert
              title={t("team.inviteErrorTitle")}
              lines={problem.lines}
            />
          ) : null}
          <DialogFooter>
            <DialogClose asChild>
              <Button type="button" variant="outline" disabled={busy}>
                {t("team.inviteCancel")}
              </Button>
            </DialogClose>
            <Button type="submit" disabled={busy || malformed || overSeats}>
              {busy ? <Loader2 className="animate-spin" /> : null}
              {t("team.inviteSubmit")}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
