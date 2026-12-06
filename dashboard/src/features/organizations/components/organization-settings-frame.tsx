import type { ComponentProps, ReactNode } from "react";
import {
  Info,
  LockOpen,
  Pencil,
  ShieldCheck,
  type LucideIcon,
} from "lucide-react";
import { Button } from "@/common/components/ui/button";
import {
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/common/components/ui/card";
import { Checkbox } from "@/common/components/ui/checkbox";
import { Label } from "@/common/components/ui/label";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/common/components/ui/select";
import {
  Table,
  TableBody,
  TableHead,
  TableHeader,
  TableRow,
} from "@/common/components/ui/table";
import { ReservedText } from "@/common/components/reserved-skeleton";
import { useTranslations } from "@/common/hooks/use-translations";
import type { en } from "@/i18n";
import { MAX_EXPORT_DAYS } from "@/features/audit/lib/audit-csv";
import {
  LOGIN_METHOD_OPTIONS,
  methodsOf,
  selectionOf,
  TWO_FACTOR_OPTIONS,
  type LoginMethodSelection,
  type TwoFactorChoice,
} from "@/features/organizations/lib/organization-login-methods";
import type { SecuritySettingSection } from "@/features/organizations/hooks/use-security-setting-draft";

/** The org name card's static header. */
export function OrganizationNameCardHeader() {
  const { t } = useTranslations();
  return (
    <CardHeader>
      <CardTitle>{t("organizations.nameTitle")}</CardTitle>
      <CardDescription>{t("organizations.nameDescription")}</CardDescription>
    </CardHeader>
  );
}

/** Org Settings → Audit Logs' static header (Render's audit-logs doc). */
export function OrganizationAuditLogsCardHeader() {
  const { t } = useTranslations();
  return (
    <CardHeader>
      <CardTitle>{t("organizations.auditTitle")}</CardTitle>
      <CardDescription>
        {t("organizations.auditDescription", { days: MAX_EXPORT_DAYS })}
      </CardDescription>
    </CardHeader>
  );
}

/** Org Settings -> Security's static header: Render's "Security" and
 *  "Configure additional security measures for all members in this
 *  organization." (w1/m792). */
export function OrganizationSecurityCardHeader() {
  const { t } = useTranslations();
  return (
    <CardHeader>
      <CardTitle>{t("organizations.securityTitle")}</CardTitle>
      <CardDescription>
        {t("organizations.securityDescription")}
      </CardDescription>
    </CardHeader>
  );
}

/** Render's two Security settings, by their `data-security-setting`. */
const SECURITY_SETTINGS = {
  "login-method": {
    titleKey: "organizations.loginMethodTitle",
    descriptionKey: "organizations.loginMethodDescription",
  },
  "two-factor": {
    titleKey: "organizations.twoFactorTitle",
    descriptionKey: "organizations.twoFactorDescription",
  },
} as const satisfies Record<
  string,
  { titleKey: keyof typeof en; descriptionKey: keyof typeof en }
>;

export type SecuritySettingName = keyof typeof SECURITY_SETTINGS;

/**
 * One Security setting as Render lays it out (w1/m792): a three-column row,
 * the heading and description in one column and the control in two, stacked
 * below `md`. The card and its skeleton both draw it.
 */
export function OrganizationSecuritySetting({
  setting,
  children,
}: {
  setting: SecuritySettingName;
  children: ReactNode;
}) {
  const { t } = useTranslations();
  const { titleKey, descriptionKey } = SECURITY_SETTINGS[setting];
  return (
    <section
      className="grid gap-4 md:grid-cols-3"
      data-security-setting={setting}
    >
      <div className="min-w-0 space-y-1 md:col-span-1">
        <h3 className="text-sm font-medium">{t(titleKey)}</h3>
        <p className="text-muted-foreground text-sm">{t(descriptionKey)}</p>
      </div>
      <div className="min-w-0 space-y-2 md:col-span-2">{children}</div>
    </section>
  );
}

/** A setting with its control (`children`), its buttons and its failure
 *  line, submitted by Save as Render's form is. */
export function SecuritySettingForm({
  setting,
  section,
  children,
}: {
  setting: SecuritySettingName;
  section: SecuritySettingSection;
  children: ReactNode;
}) {
  return (
    <form
      noValidate
      onSubmit={(event) => {
        event.preventDefault();
        section.save();
      }}
    >
      <OrganizationSecuritySetting setting={setting}>
        {children}
        <SecuritySettingButtons
          editing={section.state !== "idle"}
          canSave={section.canSave}
          saving={section.submitting}
          onEdit={section.edit}
          onCancel={section.cancel}
          error={section.error}
        />
      </OrganizationSecuritySetting>
    </form>
  );
}

/**
 * Enforce Login Method's checkboxes, "Email and password" and "Sign in with
 * Google", under Render's hidden "Login methods" label: disabled until Edit.
 */
export function LoginMethodCheckboxes({
  selection,
  disabled,
  onChange,
}: {
  selection: LoginMethodSelection;
  disabled: boolean;
  onChange?: (next: LoginMethodSelection) => void;
}) {
  const { t } = useTranslations();
  const checked = methodsOf(selection);
  return (
    <fieldset className="flex flex-col gap-2">
      <legend className="sr-only">
        {t("organizations.loginMethodsLabel")}
      </legend>
      {LOGIN_METHOD_OPTIONS.map((option) => {
        const id = `organization-login-method-${option.value}`;
        return (
          <div key={option.value} className="flex items-center gap-2">
            <Checkbox
              id={id}
              checked={checked.includes(option.value)}
              disabled={disabled}
              onCheckedChange={(next) => {
                const others = checked.filter((m) => m !== option.value);
                onChange?.(
                  selectionOf(
                    next === true ? [...others, option.value] : others,
                  ),
                );
              }}
            />
            <Label htmlFor={id} className="font-normal">
              {t(option.labelKey)}
            </Label>
          </div>
        );
      })}
    </fieldset>
  );
}

/**
 * Enforce Two-Factor Authentication's dropdown under Render's hidden
 * "Require two-factor authentication" label: "Do not enforce 2FA" (an open
 * lock) and "Enforce 2FA for all users" (a shield), "Select an option" with
 * neither, read-only until Edit.
 */
export function TwoFactorSelect({
  choice,
  readOnly,
  onChange,
}: {
  choice: TwoFactorChoice | null;
  readOnly: boolean;
  onChange?: (next: TwoFactorChoice) => void;
}) {
  const { t } = useTranslations();
  return (
    <Select
      value={choice ?? ""}
      disabled={readOnly}
      onValueChange={(next) => onChange?.(next as TwoFactorChoice)}
    >
      <SelectTrigger
        className="w-full sm:w-72"
        aria-label={t("organizations.twoFactorSelectLabel")}
      >
        {/* The value is drawn here, not only by Radix after hydration, so a
            direct load's server frame shows it too. */}
        <SelectValue
          placeholder={t("organizations.twoFactorSelectPlaceholder")}
        >
          {choice ? <TwoFactorChoiceLabel choice={choice} /> : undefined}
        </SelectValue>
      </SelectTrigger>
      <SelectContent>
        {TWO_FACTOR_OPTIONS.map(({ value }) => (
          <SelectItem key={value} value={value}>
            <TwoFactorChoiceLabel choice={value} />
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}

const TWO_FACTOR_ICONS: Readonly<Record<TwoFactorChoice, LucideIcon>> = {
  none: LockOpen,
  everyone: ShieldCheck,
};

/** A 2FA choice with its icon: an open lock, or a shield. */
function TwoFactorChoiceLabel({ choice }: { choice: TwoFactorChoice }) {
  const { t } = useTranslations();
  const Icon = TWO_FACTOR_ICONS[choice];
  const option = TWO_FACTOR_OPTIONS.find(({ value }) => value === choice)!;
  return (
    <>
      <Icon aria-hidden="true" />
      {t(option.labelKey)}
    </>
  );
}

/**
 * A setting's buttons under its control, right-aligned as Render's: a ghost
 * "Edit" with a pencil while idle; "Cancel" and "Save" while editing, Save
 * disabled while saving or while nothing changed. `error` is the failure line
 * under them.
 */
export function SecuritySettingButtons({
  editing = false,
  canSave = false,
  saving = false,
  onEdit,
  onCancel,
  error,
}: {
  editing?: boolean;
  canSave?: boolean;
  saving?: boolean;
  onEdit?: () => void;
  onCancel?: () => void;
  error?: string | null;
}) {
  const { t } = useTranslations();
  return (
    <>
      <div className="flex items-center justify-end gap-2">
        {editing ? (
          <>
            <Button type="button" variant="outline" onClick={onCancel}>
              {t("organizations.cancel")}
            </Button>
            <Button type="submit" disabled={!canSave || saving}>
              {t("organizations.securitySave")}
            </Button>
          </>
        ) : (
          <Button type="button" variant="ghost" onClick={onEdit}>
            <Pencil aria-hidden="true" />
            {t("organizations.securityEdit")}
          </Button>
        )}
      </div>
      {error ? (
        <p role="alert" className="text-destructive text-sm">
          {error}
        </p>
      ) : null}
    </>
  );
}

/** What a Member or Guest reads in the Security section, in place of both
 *  settings: Render's informative inline notice. */
export function OrganizationSecurityOwnerOnly() {
  const { t } = useTranslations();
  return (
    <p
      data-security-notice
      className="bg-muted/40 text-muted-foreground flex items-start gap-2 rounded-lg border px-4 py-3 text-sm"
    >
      <Info aria-hidden="true" className="mt-0.5 size-4 shrink-0" />
      {t("organizations.securityOwnerOnly")}
    </p>
  );
}

/** The name row: the field and, for an Owner, Save beside it. */
export const NAME_ROW_CLASS = "flex flex-col gap-3 sm:flex-row sm:items-end";

/** The org API keys table's columns (Render's Name, Key, Created, Last used). */
const ORGANIZATION_KEY_COLUMNS = [
  "organizations.auditKeysColName",
  "organizations.auditKeysColKey",
  "organizations.auditKeysColCreated",
  "organizations.auditKeysColLastUsed",
] as const;

/**
 * Audit Logs → Audit Log API Keys (w1/m657), in the card and its skeleton
 * alike: Render's heading and description with the Create API key button
 * (`action`) beside them, then `children` (the keys, or why there are none).
 */
export function OrganizationAuditLogKeysSection({
  action,
  children,
}: {
  action: ReactNode;
  children: ReactNode;
}) {
  const { t } = useTranslations();
  return (
    <section
      className="space-y-4 border-t pt-6"
      data-testid="organization-audit-log-keys"
    >
      <div className="flex flex-col gap-4 sm:flex-row sm:items-start sm:justify-between">
        <div className="min-w-0 space-y-1">
          <h3 className="text-sm font-medium">
            {t("organizations.auditKeysTitle")}
          </h3>
          <p className="text-muted-foreground text-sm">
            {t("organizations.auditKeysDescription")}
          </p>
        </div>
        <div className="shrink-0 self-start">{action}</div>
      </div>
      {children}
    </section>
  );
}

/**
 * The org API keys table with the rows passed as children; the skeleton
 * draws it with none. Name takes what the other columns leave, and below the
 * card's width the table scrolls in its card.
 */
export function OrganizationApiKeysTable({
  children,
  ...props
}: ComponentProps<"table">) {
  const { t } = useTranslations();
  return (
    <Table className="min-w-120" {...props}>
      <TableHeader>
        <TableRow>
          {ORGANIZATION_KEY_COLUMNS.map((label) => (
            <TableHead key={label}>{t(label)}</TableHead>
          ))}
          <TableHead className="w-12">
            <span className="sr-only">{t("common.colActions")}</span>
          </TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>{children}</TableBody>
    </Table>
  );
}

/** The line under the table when the org has no keys (Render's). */
export const ORGANIZATION_KEYS_EMPTY_CLASS =
  "bg-muted/40 text-muted-foreground rounded-lg p-4 text-center text-sm";

/**
 * The keys list before its keys are known, for the route's pending frame and
 * for the section while its own read is in flight (w1/m657 t007): the table's
 * header and the empty line's box, so an org without keys lands with no
 * shift and each key adds its row below, as the ready list does.
 */
export function OrganizationApiKeysFrame() {
  const { t } = useTranslations();
  return (
    <div className="space-y-2 overflow-x-auto" aria-hidden="true">
      <OrganizationApiKeysTable />
      <p className={ORGANIZATION_KEYS_EMPTY_CLASS}>
        <span className="relative inline-block">
          <ReservedText>{t("organizations.auditKeysEmpty")}</ReservedText>
        </span>
      </p>
    </div>
  );
}

/** Audit Logs' export, for anyone but an Owner (Render's text). */
export function OrganizationAuditNoPermission() {
  const { t } = useTranslations();
  return (
    <p className="text-muted-foreground text-sm">
      {t("organizations.auditNoPermission")}
    </p>
  );
}

/** Audit Log API Keys, for anyone but an Owner (Render's text). */
export function OrganizationKeysNoPermission() {
  const { t } = useTranslations();
  return (
    <p className="text-muted-foreground text-sm">
      {t("organizations.auditKeysNoPermission")}
    </p>
  );
}
