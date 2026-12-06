import { useState } from "react";
import type { ReactNode } from "react";
import { Loader2, TriangleAlert } from "lucide-react";
import { Badge } from "@/common/components/ui/badge";
import { ConfirmDialog } from "@/common/components/confirm-dialog";
import { SudoCommandField } from "@/common/components/sudo-command-field";
import { sudoCommandMatches } from "@/common/lib/sudo-command";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/common/components/ui/table";
import {
  Tabs,
  TabsContent,
  TabsList,
  TabsTrigger,
} from "@/common/components/ui/tabs";
import { RelativeAge } from "@/common/components/relative-time";
import { useTranslations } from "@/common/hooks/use-translations";
import { LoginRequirementMember } from "@/features/workspaces/components/login-requirement-member";
import { LoginRequirementPreconditionDialog } from "@/features/workspaces/components/login-requirement-precondition-dialog";
import {
  useEnforcedLoginCheck,
  type EnforcedLoginCheck,
} from "@/features/organizations/hooks/use-enforced-login-check";
import { useOrganizationLoginMethods } from "@/features/organizations/hooks/use-organization-login-methods";
import {
  ALLOW_ANY_PHRASE,
  requirePhrase,
  SELECTION_LABEL_KEYS,
  type LoginMethodSelection,
} from "@/features/organizations/lib/organization-login-methods";
import {
  LoginMethodCheckboxes,
  OrganizationSecuritySetting,
  SecuritySettingButtons,
} from "@/features/organizations/components/organization-settings-frame";
import type { Organization } from "@/features/organizations/types";

/**
 * Org Settings -> Security -> "Enforce Login Method" (w1/m792), Render's
 * section: "Email and password" and "Sign in with Google" behind Edit and
 * Save; Save opens the dialog the selection needs ("Require …", "Allow any
 * login method", "Sign in with Google"), and the write's failure line shows
 * in the open dialog and under the section.
 */
export function OrganizationLoginMethodSection({
  organization,
}: {
  organization: Pick<Organization, "id" | "allowedLoginMethods">;
}) {
  const { t } = useTranslations();
  const section = useOrganizationLoginMethods(organization);
  const editing = section.state !== "idle";
  const google = t(SELECTION_LABEL_KEYS["google-sso"]);
  return (
    <>
      <form
        noValidate
        onSubmit={(event) => {
          event.preventDefault();
          section.save();
        }}
      >
        <OrganizationSecuritySetting
          titleKey="organizations.loginMethodTitle"
          descriptionKey="organizations.loginMethodDescription"
          data-security-setting="login-method"
        >
          <LoginMethodCheckboxes
            selection={section.selection}
            disabled={!editing}
            onChange={section.select}
          />
          <SecuritySettingButtons
            editing={editing}
            canSave={section.selection !== section.saved}
            saving={section.submitting}
            onEdit={section.edit}
            onCancel={section.cancel}
            error={section.error}
          />
        </OrganizationSecuritySetting>
      </form>
      <RequireLoginMethodDialog
        open={section.state === "requiring"}
        organizationId={organization.id}
        selection={section.selection}
        submitting={section.submitting}
        error={section.error}
        onClose={section.cancel}
        onConfirm={section.confirm}
      />
      <AllowAnyLoginMethodDialog
        open={section.state === "empty-allow"}
        previous={section.saved}
        submitting={section.submitting}
        error={section.error}
        onClose={section.cancel}
        onConfirm={section.confirm}
      />
      <LoginRequirementPreconditionDialog
        requirement="googleLogin"
        open={section.state === "sign-in-needed"}
        onOpenChange={(next) => {
          if (!next) section.cancel();
        }}
        title={t("organizations.loginMethodSignInTitle", { label: google })}
        description={t("organizations.loginMethodSignInBody", {
          label: google,
        })}
      />
    </>
  );
}

/**
 * Render's type-to-confirm dialog: the sudo phrase over a hidden "Sudo
 * Command" input and the write's failure line, Close, and the critical
 * confirm, pending while the write runs and kept open when it fails.
 */
function SudoConfirmDialog({
  open,
  title,
  description,
  confirmLabel,
  phrase,
  submitting,
  error,
  onClose,
  onConfirm,
  children,
}: {
  open: boolean;
  title: string;
  description: ReactNode;
  confirmLabel: string;
  phrase: string;
  submitting: boolean;
  error: string | null;
  onClose: () => void;
  onConfirm: () => void;
  children?: ReactNode;
}) {
  const { t } = useTranslations();
  const [typed, setTyped] = useState("");
  const close = () => {
    setTyped("");
    onClose();
  };
  return (
    <ConfirmDialog
      open={open}
      onOpenChange={(next) => {
        if (!next) close();
      }}
      title={title}
      description={description}
      confirmLabel={
        <>
          {submitting ? <Loader2 className="animate-spin" /> : null}
          {confirmLabel}
        </>
      }
      cancelLabel={t("common.close")}
      pending={submitting}
      confirmDisabled={!sudoCommandMatches(typed, phrase)}
      closeOnConfirm={false}
      onCancel={close}
      onConfirm={onConfirm}
      contentClassName="max-h-[90dvh] overflow-y-auto sm:max-w-xl"
    >
      {children}
      <SudoCommandField
        id="organization-login-method-sudo"
        promptKey="organizations.sudoPrompt"
        phrase={phrase}
        value={typed}
        onValueChange={setTyped}
        hideLabel
      />
      {error ? (
        <p role="alert" className="text-destructive text-sm">
          {error}
        </p>
      ) : null}
    </ConfirmDialog>
  );
}

/** Render's "Require {label}" dialog, with the impact read's tabs. */
function RequireLoginMethodDialog({
  open,
  organizationId,
  selection,
  ...dialog
}: {
  open: boolean;
  organizationId: string;
  selection: LoginMethodSelection;
  submitting: boolean;
  error: string | null;
  onClose: () => void;
  onConfirm: () => void;
}) {
  const { t } = useTranslations();
  const impact = useEnforcedLoginCheck(organizationId, selection, open);
  const label = t(SELECTION_LABEL_KEYS[selection]);
  return (
    <SudoConfirmDialog
      {...dialog}
      open={open}
      title={t("organizations.loginMethodRequireTitle", { label })}
      confirmLabel={t("organizations.loginMethodRequireTitle", { label })}
      phrase={requirePhrase(selection)}
      description={
        impact ? (
          <>
            {t("organizations.loginMethodRequireImpact", { label })}
            {impact.disabledApiTokens.length > 0
              ? ` ${t("organizations.loginMethodRequireImpactKeys")}`
              : null}
          </>
        ) : (
          t("organizations.loginMethodRequireNoImpact", { label })
        )
      }
    >
      {impact ? (
        <LoginMethodImpact selection={selection} check={impact} />
      ) : null}
    </SudoConfirmDialog>
  );
}

/** Render's "Allow any login method" dialog. */
function AllowAnyLoginMethodDialog({
  previous,
  ...dialog
}: {
  open: boolean;
  previous: LoginMethodSelection;
  submitting: boolean;
  error: string | null;
  onClose: () => void;
  onConfirm: () => void;
}) {
  const { t } = useTranslations();
  return (
    <SudoConfirmDialog
      {...dialog}
      title={t("organizations.loginMethodAllowAnyTitle")}
      confirmLabel={t("organizations.loginMethodAllowAnyTitle")}
      phrase={ALLOW_ANY_PHRASE}
      description={t("organizations.loginMethodAllowAnyBody", {
        label: t(SELECTION_LABEL_KEYS[previous]),
      })}
    />
  );
}

/**
 * The impact read's tabs, Render's content switcher: Summary, then Members,
 * API keys and (bex's gate holds them too) SSH keys, each with its count.
 */
function LoginMethodImpact({
  selection,
  check,
}: {
  selection: LoginMethodSelection;
  check: EnforcedLoginCheck;
}) {
  const { t } = useTranslations();
  const label = t(SELECTION_LABEL_KEYS[selection]);
  // A key's owner reads with their avatar when they are listed too.
  const avatars = new Map(
    check.usersToReauth.map((u) => [u.email, u.avatarDownload]),
  );
  const keysWarning = (
    <p className="flex items-start gap-3 rounded-lg border border-amber-500/40 bg-amber-500/10 px-4 py-3 text-sm">
      <TriangleAlert
        aria-hidden="true"
        className="mt-0.5 size-4 shrink-0 text-amber-600 dark:text-amber-400"
      />
      {t("organizations.loginMethodImpactKeysWarning")}
    </p>
  );
  return (
    <Tabs defaultValue="summary" className="min-w-0">
      <TabsList className="max-w-full overflow-x-auto">
        <TabsTrigger value="summary">
          {t("organizations.loginMethodImpactSummary")}
        </TabsTrigger>
        {check.usersToReauth.length > 0 ? (
          <TabsTrigger value="members">
            {t("organizations.loginMethodImpactMembersTab", {
              total: check.usersToReauth.length,
            })}
          </TabsTrigger>
        ) : null}
        {check.disabledApiTokens.length > 0 ? (
          <TabsTrigger value="api-keys">
            {t("organizations.loginMethodImpactApiKeysTab", {
              total: check.disabledApiTokens.length,
            })}
          </TabsTrigger>
        ) : null}
        {check.disabledSshKeys.length > 0 ? (
          <TabsTrigger value="ssh-keys">
            {t("organizations.loginMethodImpactSshKeysTab", {
              total: check.disabledSshKeys.length,
            })}
          </TabsTrigger>
        ) : null}
      </TabsList>
      <TabsContent value="summary" className="space-y-4">
        <section className="rounded-lg border">
          <h4 className="bg-muted/40 rounded-t-lg px-4 py-3 text-sm font-medium">
            {t("organizations.loginMethodImpactHeading", { label })}
          </h4>
          <ul className="text-sm">
            {check.usersToReauth.length > 0 ? (
              <ImpactRow count={check.usersToReauth.length}>
                {t("organizations.loginMethodImpactReauth")}
              </ImpactRow>
            ) : null}
            {check.disabledApiTokens.length > 0 ? (
              <ImpactRow count={check.disabledApiTokens.length} critical>
                {t("organizations.loginMethodImpactApiKeys")}
              </ImpactRow>
            ) : null}
            {check.disabledSshKeys.length > 0 ? (
              <ImpactRow count={check.disabledSshKeys.length} critical>
                {t("organizations.loginMethodImpactSshKeys")}
              </ImpactRow>
            ) : null}
          </ul>
        </section>
        {keysWarning}
      </TabsContent>
      <TabsContent value="members" className="space-y-4">
        <p className="text-sm">
          {t("organizations.loginMethodImpactMembersIntro")}
        </p>
        <div className="max-h-64 overflow-auto">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>
                  {t("organizations.loginMethodImpactColEmail")}
                </TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {[...check.usersToReauth]
                .sort((a, b) => a.email.localeCompare(b.email))
                .map((user) => (
                  <TableRow key={user.id}>
                    <TableCell>
                      <LoginRequirementMember member={user} size="medium" />
                    </TableCell>
                  </TableRow>
                ))}
            </TableBody>
          </Table>
        </div>
      </TabsContent>
      <TabsContent value="api-keys" className="space-y-4">
        <p className="text-sm">
          {t("organizations.loginMethodImpactApiKeysIntro")}
        </p>
        <div className="max-h-64 overflow-auto">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>
                  {t("organizations.loginMethodImpactColApiKeyOwner")}
                </TableHead>
                <TableHead>
                  {t("organizations.loginMethodImpactColLastUsed")}
                </TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {check.disabledApiTokens.map((key) => (
                <TableRow key={key.id}>
                  <TableCell>
                    <LoginRequirementMember
                      member={{
                        email: key.ownerEmail,
                        avatarDownload: avatars.get(key.ownerEmail) ?? null,
                      }}
                      size="medium"
                    />
                  </TableCell>
                  <TableCell>
                    {key.lastUsed ? <RelativeAge value={key.lastUsed} /> : null}
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </div>
        {keysWarning}
      </TabsContent>
      <TabsContent value="ssh-keys" className="space-y-4">
        <p className="text-sm">
          {t("organizations.loginMethodImpactSshKeysIntro")}
        </p>
        <div className="max-h-64 overflow-auto">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>
                  {t("organizations.loginMethodImpactColSshKeyOwner")}
                </TableHead>
                <TableHead>
                  {t("organizations.loginMethodImpactColKeyName")}
                </TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {check.disabledSshKeys.map((key) => (
                <TableRow key={key.id}>
                  <TableCell>
                    <LoginRequirementMember
                      member={{
                        email: key.ownerEmail,
                        avatarDownload: avatars.get(key.ownerEmail) ?? null,
                      }}
                      size="medium"
                    />
                  </TableCell>
                  <TableCell className="max-w-40 truncate">
                    {key.name}
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </div>
      </TabsContent>
    </Tabs>
  );
}

function ImpactRow({
  count,
  critical,
  children,
}: {
  count: number;
  critical?: boolean;
  children: ReactNode;
}) {
  return (
    <li className="flex items-center gap-2 border-t px-4 py-3">
      <Badge
        variant={critical ? "destructive" : "secondary"}
        className="tabular-nums"
      >
        {count}
      </Badge>
      <span>{children}</span>
    </li>
  );
}
