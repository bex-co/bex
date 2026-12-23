import { useCallback, useRef, useState, type FormEvent } from "react";
import { AlertCircle, ChevronRight, ShieldCheck } from "lucide-react";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/common/components/ui/dialog";
import { Alert, AlertDescription } from "@/common/components/ui/alert";
import { Button } from "@/common/components/ui/button";
import { Checkbox } from "@/common/components/ui/checkbox";
import { Input } from "@/common/components/ui/input";
import { Label } from "@/common/components/ui/label";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/common/components/ui/select";
import { Switch } from "@/common/components/ui/switch";
import { Textarea } from "@/common/components/ui/textarea";
import { ConfirmDialog } from "@/common/components/confirm-dialog";
import { useTranslations } from "@/common/hooks/use-translations";
import { formatMediumDate } from "@/common/lib/format";
import { cn } from "@/common/lib/utils/utils";
import { useUnsavedChangesWarning } from "@/common/providers/unsaved-changes-context";
import type {
  CreateSandboxGroupCredentialInput,
  UpdateSandboxGroupCredentialInput,
} from "@/graphql/definitions";
import type { SandboxGroupCredential } from "@/features/sandbox-groups/hooks/use-sandbox-group-credentials";
import {
  CREDENTIAL_HTTP_METHODS,
  CREDENTIAL_INJECTION_TYPES,
  CREDENTIAL_PRESETS,
  CREDENTIAL_TEMPLATE_PLACEHOLDER,
  defaultInjectionName,
  isValidCredentialHost,
  isValidCredentialId,
  isValidCredentialPaths,
  isValidCredentialTemplate,
  isValidCredentialValue,
  parsePathsText,
  presetCredentialId,
  presetForDomain,
  toInjectionType,
  toggleMethod,
  type CredentialInjectionType,
  type CredentialPreset,
} from "@/features/sandbox-groups/lib/credential-presets";

/**
 * Render's New Traffic Rule and Edit credential dialog (w6/m865,
 * docs/render-artifacts/sandbox-groups.md § Credentials). A new rule starts
 * on the provider presets, then Basics → Traffic Matching → Credential
 * Injection → Summary, each step checking its own fields before Continue.
 * Editing opens on Basics with a side panel of the steps and the Enabled
 * switch, and Save sends the configuration, plus the domain and a replaced
 * secret for a caller who manages secrets (ADR122's role split).
 */

type Step = "provider" | "basics" | "matching" | "injection" | "review";
type Field = "id" | "value" | "domain" | "paths" | "name" | "template";
type Values = Record<Field, string>;

const EDIT_STEPS = ["basics", "matching", "injection"] as const;

const STEP_FIELDS: Record<(typeof EDIT_STEPS)[number], readonly Field[]> = {
  basics: ["id", "value"],
  matching: ["domain", "paths"],
  injection: ["name", "template"],
};

/** Render's field order, which picks the step an invalid save opens. */
const FIELD_ORDER: readonly Field[] = [
  "id",
  "value",
  "domain",
  "paths",
  "name",
  "template",
];

const NEXT: Record<Step, Step> = {
  provider: "basics",
  basics: "matching",
  matching: "injection",
  injection: "review",
  review: "review",
};
const BACK: Record<Step, Step> = {
  provider: "provider",
  basics: "provider",
  matching: "basics",
  injection: "matching",
  review: "injection",
};

const STEP_TITLE = {
  provider: "sandboxGroups.credNewRuleTitle",
  basics: "sandboxGroups.credStepBasics",
  matching: "sandboxGroups.credStepMatching",
  injection: "sandboxGroups.credStepInjection",
  review: "sandboxGroups.credStepReview",
} as const;

const STEP_DESCRIPTION = {
  provider: "sandboxGroups.credStepProviderHelp",
  basics: "sandboxGroups.credStepBasicsHelp",
  matching: "sandboxGroups.credStepMatchingHelp",
  injection: "sandboxGroups.credStepInjectionHelp",
  review: "sandboxGroups.credStepReviewHelp",
} as const;

const INJECTION_LABEL: Record<CredentialInjectionType, string> = {
  header: "sandboxGroups.credInjectionHeader",
  basic: "sandboxGroups.credInjectionBasic",
  cookie: "sandboxGroups.credInjectionCookie",
  query: "sandboxGroups.credInjectionQuery",
};

const NAME_LABEL: Record<CredentialInjectionType, string> = {
  header: "sandboxGroups.credHeaderName",
  basic: "sandboxGroups.credHeaderName",
  cookie: "sandboxGroups.credCookieName",
  query: "sandboxGroups.credQueryName",
};

export interface TrafficRuleDialogProps {
  /** The rule being edited; none for a new one. */
  credential?: SandboxGroupCredential;
  /**
   * Admin (`can_manage`): an existing rule's domain and secret. A new rule
   * takes both from whoever may create it (Developer and up), as on Render
   * since 2026-12-22 (w6/332).
   */
  canManageSecrets: boolean;
  onClose: () => void;
  /** Saved: the page reads the list again and says so. */
  onSaved: () => void;
  onCreate: (
    input: CreateSandboxGroupCredentialInput,
  ) => Promise<string | null>;
  onUpdate: (
    id: string,
    input: UpdateSandboxGroupCredentialInput,
  ) => Promise<string | null>;
}

function initialValues(credential?: SandboxGroupCredential): Values {
  return {
    id: credential?.id ?? "",
    value: "",
    domain: credential?.domain ?? "",
    paths: credential?.paths.join("\n") ?? "",
    name:
      credential?.injection.name ??
      (!credential || credential.injection.type === "header"
        ? "Authorization"
        : ""),
    template: credential?.injection.template ?? CREDENTIAL_TEMPLATE_PLACEHOLDER,
  };
}

/** A provider's tile: its initial, or Custom's shield. */
export function ProviderTile({
  preset,
  large = false,
}: {
  preset: CredentialPreset;
  large?: boolean;
}) {
  return (
    <span
      aria-hidden="true"
      className={cn(
        "bg-muted text-foreground flex shrink-0 items-center justify-center rounded-md font-semibold",
        large ? "size-12 text-lg" : "size-8 text-sm",
      )}
    >
      {preset.id === "custom" ? (
        <ShieldCheck className={large ? "size-6" : "size-4"} />
      ) : (
        preset.label.charAt(0)
      )}
    </span>
  );
}

export function TrafficRuleDialog({
  credential,
  canManageSecrets,
  onClose,
  onSaved,
  onCreate,
  onUpdate,
}: TrafficRuleDialogProps) {
  const { t, i18n } = useTranslations();
  const editing = credential !== undefined;
  const [initial] = useState(() => initialValues(credential));
  const [step, setStep] = useState<Step>(editing ? "basics" : "provider");
  const [preset, setPreset] = useState(() =>
    presetForDomain(credential?.domain ?? ""),
  );
  const [values, setValues] = useState<Values>(initial);
  const [errors, setErrors] = useState<Partial<Record<Field, string>>>({});
  const [injectionType, setInjectionType] = useState<CredentialInjectionType>(
    toInjectionType(credential?.injection.type ?? "header"),
  );
  const [enabled, setEnabled] = useState(credential?.enabled ?? true);
  const [methods, setMethods] = useState<string[]>(() => [
    ...(credential?.methods ?? []),
  ]);
  const [advancedOpen, setAdvancedOpen] = useState(
    initial.template !== CREDENTIAL_TEMPLATE_PLACEHOLDER,
  );
  const [replaceSecret, setReplaceSecret] = useState(false);
  const [serverError, setServerError] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [discarding, setDiscarding] = useState(false);
  const formRef = useRef<HTMLFormElement>(null);

  const dirty =
    FIELD_ORDER.some((field) => values[field] !== initial[field]) ||
    replaceSecret ||
    enabled !== (credential?.enabled ?? true) ||
    methods.join(",") !== (credential?.methods ?? []).join(",") ||
    injectionType !== (credential?.injection.type ?? "header");
  const unchanged = editing && !dirty;

  const firstInput = useCallback(
    () => formRef.current?.querySelector<HTMLElement>("input,textarea") ?? null,
    [],
  );
  useUnsavedChangesWarning(
    dirty,
    t("sandboxGroups.credUnsavedLabel"),
    firstInput,
  );

  const showSecret = !editing || (canManageSecrets && replaceSecret);
  const domainEditable = !editing || canManageSecrets;

  const setField = (field: Field, value: string) => {
    setValues((prev) => ({ ...prev, [field]: value }));
    setErrors((prev) => ({ ...prev, [field]: undefined }));
  };

  /** Render's message for a field, or undefined when it passes. */
  const check = (field: Field): string | undefined => {
    const value = values[field];
    switch (field) {
      case "id":
        if (!value) return t("sandboxGroups.credRequired");
        return isValidCredentialId(value)
          ? undefined
          : t("sandboxGroups.credIdInvalid");
      case "value":
        return !showSecret || isValidCredentialValue(value)
          ? undefined
          : t("sandboxGroups.credSecretInvalid");
      case "domain":
        if (!value) return t("sandboxGroups.credRequired");
        return isValidCredentialHost(value)
          ? undefined
          : t("sandboxGroups.credHostInvalid");
      case "paths":
        return isValidCredentialPaths(value)
          ? undefined
          : t("sandboxGroups.credPathsInvalid");
      case "name":
        return injectionType === "basic" || value
          ? undefined
          : t("sandboxGroups.credRequired");
      case "template":
        return isValidCredentialTemplate(value)
          ? undefined
          : t("sandboxGroups.credTemplateInvalid", {
              token: CREDENTIAL_TEMPLATE_PLACEHOLDER,
            });
    }
  };

  /** Checks `fields`, shows their messages, and answers the first failing. */
  const validate = (fields: readonly Field[]): Field | undefined => {
    const found = Object.fromEntries(fields.map((f) => [f, check(f)]));
    setErrors((prev) => ({ ...prev, ...found }));
    if (found.template) setAdvancedOpen(true);
    return fields.find((f) => found[f]);
  };

  const stepOf = (field: Field): Step =>
    EDIT_STEPS.find((s) => STEP_FIELDS[s].includes(field)) ?? "basics";

  const choosePreset = (next: CredentialPreset) => {
    setPreset(next);
    setValues((prev) => ({
      ...prev,
      id: presetCredentialId(next),
      domain: next.domain,
      name: next.header,
      template: next.template,
    }));
    setInjectionType("header");
    setAdvancedOpen(next.template !== CREDENTIAL_TEMPLATE_PLACEHOLDER);
    setErrors({});
    setStep("basics");
  };

  const chooseInjectionType = (raw: string) => {
    const next = toInjectionType(raw);
    if (next === injectionType) return;
    setInjectionType(next);
    setField("name", defaultInjectionName(next));
  };

  const requestClose = () => {
    if (submitting) return;
    if (dirty) setDiscarding(true);
    else onClose();
  };

  const save = async () => {
    const invalid = validate(FIELD_ORDER);
    if (invalid) {
      setStep(stepOf(invalid));
      return;
    }
    setSubmitting(true);
    setServerError("");
    const config = {
      enabled,
      methods,
      paths: parsePathsText(values.paths),
      injection: {
        type: injectionType,
        ...(injectionType === "basic" ? {} : { name: values.name }),
        template: values.template || CREDENTIAL_TEMPLATE_PLACEHOLDER,
      },
    };
    const failure = editing
      ? await onUpdate(credential.id, {
          ...config,
          ...(canManageSecrets ? { domain: values.domain } : {}),
          ...(canManageSecrets && replaceSecret ? { value: values.value } : {}),
        })
      : await onCreate({
          ...config,
          id: values.id,
          domain: values.domain,
          value: values.value,
        });
    setSubmitting(false);
    if (failure) {
      setServerError(failure);
      return;
    }
    onSaved();
  };

  const onSubmit = (e: FormEvent) => {
    e.preventDefault();
    if (unchanged || submitting) return;
    if (!editing && step !== "review") {
      if (step !== "provider" && !validate(STEP_FIELDS[step])) {
        setStep(NEXT[step]);
      }
      return;
    }
    void save();
  };

  const error = (field: Field) =>
    errors[field] ? (
      <p className="text-destructive text-xs" role="alert">
        {errors[field]}
      </p>
    ) : null;

  const help = (field: Field, text: string) =>
    error(field) ?? <p className="text-muted-foreground text-xs">{text}</p>;

  const reviewMethods = methods.join(", ") || t("sandboxGroups.credAllMethods");
  const reviewPaths =
    parsePathsText(values.paths).join(", ") || t("sandboxGroups.credAllPaths");

  const updatedAt = credential?.version.updatedAt;

  return (
    <>
      <Dialog open onOpenChange={(open) => !open && requestClose()}>
        <DialogContent
          className={cn(
            "flex max-h-[calc(100dvh-4rem)] flex-col gap-0 overflow-hidden p-0",
            editing ? "sm:max-w-3xl" : "sm:max-w-lg",
          )}
        >
          <DialogHeader className="shrink-0 border-b px-6 py-4 pr-12">
            <DialogTitle className="[overflow-wrap:anywhere]">
              {editing
                ? t("sandboxGroups.credEditTitle", { id: credential.id })
                : t("sandboxGroups.credNewRuleTitle")}
            </DialogTitle>
            {step === "provider" ? (
              <DialogDescription>
                {t(STEP_DESCRIPTION.provider)}
              </DialogDescription>
            ) : (
              <DialogDescription className="sr-only">
                {t(STEP_DESCRIPTION[step])}
              </DialogDescription>
            )}
          </DialogHeader>
          <form
            ref={formRef}
            noValidate
            onSubmit={onSubmit}
            className="flex min-h-0 flex-1 flex-col md:flex-row"
          >
            {editing ? (
              <aside className="bg-muted/40 shrink-0 border-b p-5 md:w-[274px] md:border-r md:border-b-0">
                <div className="flex items-center gap-2">
                  <ProviderTile preset={preset} />
                  <div className="min-w-0 flex-1">
                    <p className="text-sm font-semibold break-words">
                      {credential.id}
                    </p>
                    <p className="text-muted-foreground text-xs">
                      {updatedAt
                        ? t("sandboxGroups.credUpdatedOn", {
                            date: formatMediumDate(updatedAt, i18n.language),
                          })
                        : t("sandboxGroups.credNoVersion")}
                    </p>
                  </div>
                  <Switch
                    checked={enabled}
                    onCheckedChange={setEnabled}
                    aria-label={t("sandboxGroups.credEnabled")}
                  />
                </div>
                <nav
                  aria-label={t("sandboxGroups.credSettingsNav")}
                  className="mt-5 flex flex-wrap gap-1 md:flex-col"
                >
                  {EDIT_STEPS.map((s) => (
                    <Button
                      key={s}
                      type="button"
                      variant="ghost"
                      size="sm"
                      aria-current={step === s ? "step" : undefined}
                      className={cn(
                        "justify-start",
                        step === s && "bg-accent text-accent-foreground",
                      )}
                      onClick={() => setStep(s)}
                    >
                      {t(STEP_TITLE[s])}
                    </Button>
                  ))}
                </nav>
              </aside>
            ) : null}

            <div className="flex min-h-0 min-w-0 flex-1 flex-col">
              <div className="min-h-0 flex-1 overflow-y-auto px-6 py-5">
                {step === "provider" ? (
                  <ul className="-mx-3 divide-y">
                    {CREDENTIAL_PRESETS.map((p) => (
                      <li key={p.id}>
                        <Button
                          type="button"
                          variant="ghost"
                          className="h-auto min-h-[72px] w-full justify-start gap-3 px-3"
                          onClick={() => choosePreset(p)}
                        >
                          <ProviderTile preset={p} large />
                          <span className="flex-1 text-left">
                            {p.id === "custom"
                              ? t("sandboxGroups.credPresetCustom")
                              : p.label}
                          </span>
                          <ChevronRight
                            className="text-muted-foreground size-4"
                            aria-hidden="true"
                          />
                        </Button>
                      </li>
                    ))}
                  </ul>
                ) : (
                  <div className="mb-6">
                    <h2 className="text-base font-semibold">
                      {!editing && step === "basics"
                        ? preset.id === "custom"
                          ? t("sandboxGroups.credSetUpCustom")
                          : t("sandboxGroups.credSetUpProvider", {
                              provider: preset.label,
                            })
                        : t(STEP_TITLE[step])}
                    </h2>
                    <p className="text-muted-foreground mt-1 text-sm">
                      {t(STEP_DESCRIPTION[step])}
                    </p>
                  </div>
                )}

                {step === "basics" ? (
                  <div className="space-y-5">
                    <div className="space-y-1.5">
                      <Label htmlFor="rule-id">
                        {t("sandboxGroups.credFieldId")}
                      </Label>
                      <Input
                        id="rule-id"
                        value={values.id}
                        readOnly={editing}
                        aria-invalid={!!errors.id}
                        onChange={(e) => setField("id", e.target.value)}
                      />
                      {error("id")}
                    </div>
                    {editing && canManageSecrets ? (
                      <CheckboxRow
                        id="rule-replace"
                        checked={replaceSecret}
                        onChange={(on) => {
                          setReplaceSecret(on);
                          setField("value", "");
                        }}
                        label={t("sandboxGroups.credReplaceSecret")}
                      />
                    ) : null}
                    {showSecret ? (
                      <div className="space-y-1.5">
                        <Label htmlFor="rule-value">
                          {t("sandboxGroups.credFieldSecret")}
                        </Label>
                        <Input
                          id="rule-value"
                          type="password"
                          autoComplete="new-password"
                          value={values.value}
                          aria-invalid={!!errors.value}
                          onChange={(e) => setField("value", e.target.value)}
                        />
                        {help("value", t("sandboxGroups.credSecretHelp"))}
                      </div>
                    ) : null}
                    {!editing ? (
                      <CheckboxRow
                        id="rule-enabled"
                        checked={enabled}
                        onChange={setEnabled}
                        label={t("sandboxGroups.credEnabled")}
                      />
                    ) : null}
                  </div>
                ) : null}

                {step === "matching" ? (
                  <div className="space-y-6">
                    <div className="space-y-1.5">
                      <Label htmlFor="rule-domain">
                        {t("sandboxGroups.credHostName")}
                      </Label>
                      <Input
                        id="rule-domain"
                        value={values.domain}
                        readOnly={!domainEditable}
                        aria-invalid={!!errors.domain}
                        onChange={(e) => setField("domain", e.target.value)}
                      />
                      {help(
                        "domain",
                        domainEditable
                          ? t("sandboxGroups.credHostHelp")
                          : t("sandboxGroups.credHostReadOnlyHelp"),
                      )}
                    </div>
                    <div>
                      <h3 className="text-muted-foreground mb-4 text-sm font-medium">
                        {t("sandboxGroups.credAdditionalConditions")}
                      </h3>
                      <div className="space-y-5">
                        <fieldset>
                          <legend className="mb-2 text-sm font-medium">
                            {t("sandboxGroups.credMethodsLegend")}
                          </legend>
                          <p className="text-muted-foreground mb-3 text-xs">
                            {t("sandboxGroups.credMethodsHelp")}
                          </p>
                          <div className="space-y-3">
                            <CheckboxRow
                              id="rule-all-methods"
                              checked={methods.length === 0}
                              onChange={() => setMethods([])}
                              label={t("sandboxGroups.credAllMethods")}
                            />
                            <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
                              {CREDENTIAL_HTTP_METHODS.map((m) => (
                                <CheckboxRow
                                  key={m}
                                  id={`rule-method-${m}`}
                                  checked={methods.includes(m)}
                                  onChange={(on) =>
                                    setMethods((prev) =>
                                      toggleMethod(prev, m, on),
                                    )
                                  }
                                  label={m}
                                />
                              ))}
                            </div>
                          </div>
                        </fieldset>
                        <div className="space-y-1.5">
                          <Label htmlFor="rule-paths">
                            {t("sandboxGroups.credPaths")}
                          </Label>
                          <Textarea
                            id="rule-paths"
                            rows={3}
                            value={values.paths}
                            aria-invalid={!!errors.paths}
                            onChange={(e) => setField("paths", e.target.value)}
                          />
                          {help("paths", t("sandboxGroups.credPathsHelp"))}
                        </div>
                      </div>
                    </div>
                  </div>
                ) : null}

                {step === "injection" ? (
                  <div>
                    <h3 className="text-muted-foreground mb-4 text-sm font-medium">
                      {t("sandboxGroups.credValues")}
                    </h3>
                    <div className="space-y-4">
                      <div className="space-y-1.5">
                        <Label htmlFor="rule-injection-type">
                          {t("sandboxGroups.credInjectionType")}
                        </Label>
                        <Select
                          value={injectionType}
                          onValueChange={chooseInjectionType}
                        >
                          <SelectTrigger id="rule-injection-type">
                            <SelectValue />
                          </SelectTrigger>
                          <SelectContent>
                            {CREDENTIAL_INJECTION_TYPES.map((type) => (
                              <SelectItem key={type} value={type}>
                                {t(INJECTION_LABEL[type])}
                              </SelectItem>
                            ))}
                          </SelectContent>
                        </Select>
                      </div>
                      {injectionType !== "basic" ? (
                        <div className="space-y-1.5">
                          <Label htmlFor="rule-name">
                            {t(NAME_LABEL[injectionType])}
                          </Label>
                          <Input
                            id="rule-name"
                            value={values.name}
                            aria-invalid={!!errors.name}
                            onChange={(e) => setField("name", e.target.value)}
                          />
                          {error("name")}
                        </div>
                      ) : null}
                      <div className="rounded-md border">
                        <Button
                          type="button"
                          variant="ghost"
                          size="sm"
                          aria-expanded={advancedOpen}
                          aria-controls="rule-advanced"
                          className="w-full justify-between"
                          onClick={() => setAdvancedOpen((open) => !open)}
                        >
                          {t("sandboxGroups.credAdvanced")}
                          <ChevronRight
                            aria-hidden="true"
                            className={cn(
                              "size-4 transition-transform",
                              advancedOpen && "rotate-90",
                            )}
                          />
                        </Button>
                        {advancedOpen ? (
                          <div
                            id="rule-advanced"
                            className="space-y-1.5 border-t p-3"
                          >
                            <Label htmlFor="rule-template">
                              {t("sandboxGroups.credTemplate")}
                            </Label>
                            <Input
                              id="rule-template"
                              value={values.template}
                              aria-invalid={!!errors.template}
                              onChange={(e) =>
                                setField("template", e.target.value)
                              }
                            />
                            {help(
                              "template",
                              t("sandboxGroups.credTemplateHelp", {
                                token: CREDENTIAL_TEMPLATE_PLACEHOLDER,
                              }),
                            )}
                          </div>
                        ) : null}
                      </div>
                      {editing && !replaceSecret ? (
                        <div className="bg-muted/40 text-muted-foreground flex items-center gap-2 rounded-md p-3 text-xs">
                          <ShieldCheck className="size-4" aria-hidden="true" />
                          {t("sandboxGroups.credCurrentSecret")}
                        </div>
                      ) : null}
                    </div>
                  </div>
                ) : null}

                {step === "review" ? (
                  <div className="space-y-6">
                    <ReviewSection
                      title={t("sandboxGroups.credStepBasics")}
                      editLabel={t("sandboxGroups.credEditBasics")}
                      onEdit={() => setStep("basics")}
                      primary={values.id}
                      secondary={`${enabled ? t("sandboxGroups.credEnabled") : t("sandboxGroups.credDisabled")} · ${t("sandboxGroups.credSecretHidden")}`}
                    />
                    <ReviewSection
                      title={t("sandboxGroups.credStepMatching")}
                      editLabel={t("sandboxGroups.credEditMatching")}
                      onEdit={() => setStep("matching")}
                      primary={values.domain}
                      secondary={`${reviewMethods} · ${reviewPaths}`}
                    />
                    <ReviewSection
                      title={t("sandboxGroups.credStepInjection")}
                      editLabel={t("sandboxGroups.credEditInjection")}
                      onEdit={() => setStep("injection")}
                      primary={
                        injectionType === "basic"
                          ? t(INJECTION_LABEL.basic)
                          : `${t(INJECTION_LABEL[injectionType])} · ${values.name}`
                      }
                      secondary={
                        values.template || CREDENTIAL_TEMPLATE_PLACEHOLDER
                      }
                      last
                    />
                  </div>
                ) : null}

                {serverError ? (
                  <Alert variant="destructive" className="mt-4" role="alert">
                    <AlertCircle className="size-4" />
                    <AlertDescription>{serverError}</AlertDescription>
                  </Alert>
                ) : null}
              </div>

              {step !== "provider" ? (
                <DialogFooter className="shrink-0 border-t px-6 py-4">
                  {!editing ? (
                    <Button
                      type="button"
                      variant="outline"
                      disabled={submitting}
                      onClick={() => setStep(BACK[step])}
                    >
                      {t("sandboxGroups.credBack")}
                    </Button>
                  ) : null}
                  <Button type="submit" disabled={unchanged || submitting}>
                    {editing
                      ? t("sandboxGroups.credSave")
                      : step === "review"
                        ? t("sandboxGroups.credCreateRule")
                        : t("sandboxGroups.credContinue")}
                  </Button>
                </DialogFooter>
              ) : null}
            </div>
          </form>
        </DialogContent>
      </Dialog>

      <ConfirmDialog
        open={discarding}
        onOpenChange={setDiscarding}
        title={t("sandboxGroups.credDiscardTitle")}
        description={t("sandboxGroups.credDiscardBody")}
        cancelLabel={t("sandboxGroups.credKeepEditing")}
        confirmLabel={t("sandboxGroups.credDiscard")}
        onConfirm={onClose}
      />
    </>
  );
}

function CheckboxRow({
  id,
  checked,
  onChange,
  label,
}: {
  id: string;
  checked: boolean;
  onChange: (checked: boolean) => void;
  label: string;
}) {
  return (
    <div className="flex items-center gap-2">
      <Checkbox
        id={id}
        checked={checked}
        onCheckedChange={(next) => onChange(next === true)}
      />
      <Label htmlFor={id} className="font-normal">
        {label}
      </Label>
    </div>
  );
}

function ReviewSection({
  title,
  editLabel,
  onEdit,
  primary,
  secondary,
  last = false,
}: {
  title: string;
  editLabel: string;
  onEdit: () => void;
  primary: string;
  secondary: string;
  last?: boolean;
}) {
  return (
    <section className={cn(!last && "border-b pb-5")}>
      <div className="mb-3 flex items-center justify-between gap-4">
        <h3 className="text-sm font-semibold">{title}</h3>
        <Button type="button" variant="ghost" size="sm" onClick={onEdit}>
          {editLabel}
        </Button>
      </div>
      <p className="text-sm break-words">{primary}</p>
      <p className="text-muted-foreground text-xs break-words">{secondary}</p>
    </section>
  );
}
