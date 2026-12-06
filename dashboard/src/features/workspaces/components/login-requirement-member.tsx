import { UserAvatar } from "@/features/avatars/components/avatar";
import type { LoginRequirementMemberView } from "@/features/workspaces/types";

/**
 * One member of a login requirement's lists, the members dialog's and the
 * confirmation's, as Render draws both (w1/217,
 * docs/render-artifacts/workspace-2fa-reminders.md): the avatar at `small`
 * (the member's upload, else their Gravatar, else their monogram) and the
 * email, which truncates. A member bex has no email for reads by name, else
 * by id.
 */
export function LoginRequirementMember({
  member,
}: {
  member: LoginRequirementMemberView;
}) {
  return (
    <span className="flex min-w-0 items-center gap-2">
      <UserAvatar
        email={member.email}
        imageURL={member.avatarDownload?.url}
        size="small"
      />
      <span className="min-w-0 truncate">
        {member.email || member.name || member.userId}
      </span>
    </span>
  );
}
