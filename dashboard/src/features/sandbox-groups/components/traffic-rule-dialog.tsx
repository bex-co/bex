import {
  useCallback,
  useRef,
  useState,
  type FormEvent,
  type ReactNode,
} from "react";
import { flushSync } from "react-dom";
import { Trans } from "react-i18next";
import { AlertCircle, ChevronRight, Info, ShieldCheck } from "lucide-react";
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
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/common/components/ui/popover";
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
import { goToField } from "@/common/lib/go-to-field";
import { cn } from "@/common/lib/utils/utils";
import { useUnsavedChangesWarning } from "@/common/providers/unsaved-changes-context";
import type {
  CreateSandboxGroupCredentialInput,
  UpdateSandboxGroupCredentialInput,
} from "@/graphql/definitions";
import type { SandboxGroupCredential } from "@/features/sandbox-groups/hooks/use-sandbox-group-credentials";
import {
  CREDENTIAL_HTTP_METHODS,
  CREDENTIAL_INJECTION_LABEL,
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
 * Render's rule dialog (w6/m1161, docs/render-artifacts/sandbox-groups.md
 * § Credentials). A new rule starts on the provider presets ("New rule"),
 * then Basics → Traffic Matching → Credential Injection → Summary, the
 * dialog's header naming each step, and each step checking its own fields
 * before Continue. Editing opens on Basics with a side panel of the steps and
 * the Enabled switch, and Save sends only what changed: the configuration,
 * plus the domain and a replaced secret for a caller who manages secrets
 * (ADR122's role split).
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

const NAME_LABEL = {
  header: "sandboxGroups.credHeaderName",
  basic: "sandboxGroups.credHeaderName",
  cookie: "sandboxGroups.credCookieName",
  query: "sandboxGroups.credQueryName",
} as const satisfies Record<CredentialInjectionType, string>;

/** Render's Path examples, each path with what it matches. */
const PATH_EXAMPLES = [
  ["/user", "sandboxGroups.credPathExampleExact"],
  ["/users/*/repos", "sandboxGroups.credPathExampleOne"],
  ["/users/**/repos", "sandboxGroups.credPathExampleMany"],
] as const;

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

/**
 * A provider's tile: bex's own mark for its API, as Render draws its own for
 * Render's; the initial of any other provider, GH for GitHub so it is not
 * Google's G; Custom's shield.
 */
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
      ) : preset.id === "bex" ? (
        <img
          src="/logo.webp"
          alt=""
          className={cn("rounded-sm", large ? "size-6" : "size-4")}
        />
      ) : preset.id === "github" ? (
        "GH"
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
  /** The wrong field the last press was made in, if it was made in one. */
  const [pressedIn, setPressedIn] = useState<Field>();
  const [injectionType, setInjectionType] = useState<CredentialInjectionType>(
    toInjectionType(credential?.injection.type ?? "header"),
  );
  // Only Edit's switch turns a rule off: a new one is created enabled.
  const [enabled, setEnabled] = useState(credential?.enabled ?? true);
  const [methods, setMethods] = useState<string[]>(() => [
    ...(credential?.methods ?? []),
  ]);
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
        // An existing rule's id is read-only, and Render leaves it unchecked.
        if (editing) return undefined;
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
        // An edit that leaves the paths as they were passes, as on Render.
        return (editing && value === initial.paths) ||
          isValidCredentialPaths(value)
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

  const stepOf = (field: Field): Step =>
    EDIT_STEPS.find((s) => STEP_FIELDS[s].includes(field)) ?? "basics";

  /**
   * Checks `fields`, and says whether they pass. If not, it shows their
   * messages and goes to the first failing one, on its step.
   */
  const passes = (fields: readonly Field[]): boolean => {
    const found = Object.fromEntries(fields.map((f) => [f, check(f)]));
    const wrong = fields.find((f) => found[f]);
    const field = () => document.getElementById(`rule-${wrong}`);
    const inField = !!wrong && document.activeElement === field();
    flushSync(() => {
      setPressedIn(inField ? wrong : undefined);
      setErrors((prev) => ({ ...prev, ...found }));
      if (wrong) setStep(stepOf(wrong));
    });
    if (wrong) goToField(field());
    return !wrong;
  };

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
    setErrors({});
    setServerError("");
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

  const injection = {
    type: injectionType,
    ...(injectionType === "basic" ? {} : { name: values.name }),
    template: values.template || CREDENTIAL_TEMPLATE_PLACEHOLDER,
  };
  const paths = parsePathsText(values.paths);

  /** An edit's patch: only the fields that changed, as Render sends. */
  const changes = (
    before: SandboxGroupCredential,
  ): UpdateSandboxGroupCredentialInput => {
    const injectionChanged =
      injection.type !== before.injection.type ||
      (injection.name || null) !== (before.injection.name || null) ||
      injection.template !==
        (before.injection.template ?? CREDENTIAL_TEMPLATE_PLACEHOLDER);
    return {
      ...(enabled !== before.enabled ? { enabled } : {}),
      ...(methods.join(",") !== before.methods.join(",") ? { methods } : {}),
      ...(paths.join("\n") !== initial.paths ? { paths } : {}),
      ...(injectionChanged ? { injection } : {}),
      ...(canManageSecrets && values.domain !== before.domain
        ? { domain: values.domain }
        : {}),
      ...(canManageSecrets && replaceSecret ? { value: values.value } : {}),
    };
  };

  const submit = async (send: () => Promise<string | null>) => {
    setSubmitting(true);
    setServerError("");
    const failure = await send();
    setSubmitting(false);
    if (failure) setServerError(failure);
    else onSaved();
  };

  const save = async () => {
    if (!passes(FIELD_ORDER)) return;
    if (!editing) {
      await submit(() =>
        onCreate({
          id: values.id,
          domain: values.domain,
          value: values.value,
          enabled,
          methods,
          paths,
          injection,
        }),
      );
      return;
    }
    const patch = changes(credential);
    // Nothing to send: Render closes without a request.
    if (Object.keys(patch).length === 0) onClose();
    else await submit(() => onUpdate(credential.id, patch));
  };

  const onSubmit = (e: FormEvent) => {
    e.preventDefault();
    if (unchanged || submitting) return;
    if (!editing && step !== "review") {
      if (step !== "provider" && passes(STEP_FIELDS[step])) {
        setStep(NEXT[step]);
      }
      return;
    }
    void save();
  };

  /** Marks a wrong field, and ties its message to it. */
  const mark = (field: Field) => ({
    "aria-invalid": !!errors[field],
    "aria-describedby": errors[field] ? `rule-${field}-error` : undefined,
  });

  // A press takes the focus to the first wrong field, which reads its message
  // out. With the focus there already nothing would, so then it is an alert.
  const error = (field: Field) =>
    errors[field] ? (
      <p
        id={`rule-${field}-error`}
        className="text-destructive text-xs"
        role={field === pressedIn ? "alert" : undefined}
      >
        {errors[field]}
      </p>
    ) : null;

  const help = (field: Field, text: string) =>
    error(field) ?? <p className="text-muted-foreground text-xs">{text}</p>;

  const settingUp = !editing && step === "basics";
  const title = settingUp
    ? preset.id === "custom"
      ? t("sandboxGroups.credSetUpCustom")
      : t("sandboxGroups.credSetUpProvider", { provider: preset.label })
    : t(STEP_TITLE[step]);
  const description =
    settingUp && preset.keys ? (
      <Trans
        i18nKey="sandboxGroups.credSetUpKeys"
        values={{ name: t(preset.keys.labelKey) }}
        components={{ a: <KeysLink href={preset.keys.url} /> }}
      />
    ) : (
      t(STEP_DESCRIPTION[step])
    );

  const nameLabel = t(NAME_LABEL[injectionType]);
  const valuesSummary =
    injectionType === "basic"
      ? injection.template
      : `${values.name}${injectionType === "header" ? ": " : "="}${injection.template}`;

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
          <form
            ref={formRef}
            noValidate
            onSubmit={onSubmit}
            className="flex min-h-0 flex-1 flex-col md:flex-row"
          >
            {editing ? (
              <aside className="bg-muted/40 shrink-0 border-b p-5 md:w-[274px] md:border-r md:border-b-0">
                {/* Clear of the dialog's close button while the panel is on top. */}
                <div className="flex items-center gap-2 pr-8 md:pr-0">
                  <ProviderTile preset={preset} />
                  <div className="min-w-0 flex-1">
                    <p className="text-sm font-semibold [overflow-wrap:anywhere]">
                      {credential.domain}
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
              <DialogHeader className="shrink-0 border-b px-6 py-4">
                <DialogTitle className="[overflow-wrap:anywhere]">
                  {title}
                </DialogTitle>
                <DialogDescription>{description}</DialogDescription>
              </DialogHeader>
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
                ) : null}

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
                        {...mark("id")}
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
                          {...mark("value")}
                          onChange={(e) => setField("value", e.target.value)}
                        />
                        {help("value", t("sandboxGroups.credSecretHelp"))}
                      </div>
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
                        {...mark("domain")}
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
                            {...mark("paths")}
                            onChange={(e) => setField("paths", e.target.value)}
                          />
                          <div className="flex items-center gap-1">
                            {help("paths", t("sandboxGroups.credPathsHelp"))}
                            <PathExamples />
                          </div>
                        </div>
                      </div>
                    </div>
                  </div>
                ) : null}

                {step === "injection" ? (
                  <div className="space-y-4">
                    <fieldset>
                      <legend className="text-sm font-medium">
                        {t("sandboxGroups.credValues")}
                      </legend>
                      <p className="text-muted-foreground text-xs">
                        {t("sandboxGroups.credValuesHelp", {
                          token: CREDENTIAL_TEMPLATE_PLACEHOLDER,
                        })}
                      </p>
                      {/* Render's one row of three from sm up; below it, the type
                          takes a line of its own so the fields stay legible. */}
                      <div className="mt-2 grid grid-cols-2 items-start gap-2 sm:grid-cols-[minmax(0,7rem)_minmax(0,1fr)_minmax(0,1fr)]">
                        <div className="col-span-2 sm:col-span-1">
                          <Label
                            htmlFor="rule-injection-type"
                            className="sr-only"
                          >
                            {t("sandboxGroups.credInjectionType")}
                          </Label>
                          <Select
                            value={injectionType}
                            onValueChange={chooseInjectionType}
                          >
                            <SelectTrigger
                              id="rule-injection-type"
                              className="w-full"
                            >
                              <SelectValue />
                            </SelectTrigger>
                            <SelectContent>
                              {CREDENTIAL_INJECTION_TYPES.map((type) => (
                                <SelectItem key={type} value={type}>
                                  {t(CREDENTIAL_INJECTION_LABEL[type])}
                                </SelectItem>
                              ))}
                            </SelectContent>
                          </Select>
                        </div>
                        {injectionType !== "basic" ? (
                          <div className="space-y-1.5">
                            <Label htmlFor="rule-name" className="sr-only">
                              {nameLabel}
                            </Label>
                            <Input
                              id="rule-name"
                              placeholder={nameLabel}
                              value={values.name}
                              {...mark("name")}
                              onChange={(e) => setField("name", e.target.value)}
                            />
                            {error("name")}
                          </div>
                        ) : null}
                        <div
                          className={cn(
                            "space-y-1.5",
                            injectionType === "basic" && "col-span-2",
                          )}
                        >
                          <Label htmlFor="rule-template" className="sr-only">
                            {t("sandboxGroups.credTemplate")}
                          </Label>
                          <Input
                            id="rule-template"
                            placeholder={CREDENTIAL_TEMPLATE_PLACEHOLDER}
                            value={values.template}
                            {...mark("template")}
                            onChange={(e) =>
                              setField("template", e.target.value)
                            }
                          />
                          {error("template")}
                        </div>
                      </div>
                    </fieldset>
                    {editing && !replaceSecret ? (
                      <div className="bg-muted/40 text-muted-foreground flex items-center gap-2 rounded-md p-3 text-xs">
                        <ShieldCheck className="size-4" aria-hidden="true" />
                        {t("sandboxGroups.credCurrentSecret")}
                      </div>
                    ) : null}
                  </div>
                ) : null}

                {step === "review" ? (
                  <div className="space-y-5">
                    <SummarySection
                      title={t("sandboxGroups.credRequestsMatching")}
                      editLabel={t("sandboxGroups.credEditRequestsMatching")}
                      onEdit={() => setStep("matching")}
                      rows={[[t("sandboxGroups.credHostName"), values.domain]]}
                    />
                    <SummarySection
                      title={t("sandboxGroups.credAdditionalConditions")}
                      editLabel={t(
                        "sandboxGroups.credEditAdditionalConditions",
                      )}
                      onEdit={() => setStep("matching")}
                      rows={[
                        [
                          t("sandboxGroups.credMethods"),
                          methods.join(", ") ||
                            t("sandboxGroups.credAllMethods"),
                        ],
                        [
                          t("sandboxGroups.credPaths"),
                          paths.join(", ") || t("sandboxGroups.credAllPaths"),
                        ],
                      ]}
                    />
                    <SummarySection
                      title={t("sandboxGroups.credValues")}
                      editLabel={t("sandboxGroups.credEditValues")}
                      onEdit={() => setStep("injection")}
                      rows={[
                        [
                          t(CREDENTIAL_INJECTION_LABEL[injectionType]),
                          valuesSummary,
                        ],
                      ]}
                    />
                  </div>
                ) : null}

                {serverError && step !== "provider" ? (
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

/**
 * Render's Path examples toggletip beside the Paths help: what `*` and `**`
 * match. Render's View docs link is left out, as bex publishes no sandbox
 * docs page.
 */
function PathExamples() {
  const { t } = useTranslations();
  const label = t("sandboxGroups.credPathExamples");
  return (
    <Popover>
      <PopoverTrigger asChild>
        <Button
          type="button"
          variant="ghost"
          size="icon-sm"
          className="text-muted-foreground size-6 shrink-0"
          aria-label={label}
        >
          <Info className="size-3.5" aria-hidden="true" />
        </Button>
      </PopoverTrigger>
      <PopoverContent
        side="right"
        align="start"
        aria-label={label}
        className="w-[25.5rem] max-w-[calc(100vw-2rem)] space-y-3 text-xs"
      >
        <p className="text-sm font-semibold">{label}</p>
        <p>{t("sandboxGroups.credPathExamplesHelp")}</p>
        <table className="w-full border text-left">
          <thead>
            <tr>
              <th className="border p-2 font-semibold">
                {t("sandboxGroups.credPathExamplesPath")}
              </th>
              <th className="border p-2 font-semibold">
                {t("sandboxGroups.credPathExamplesDescription")}
              </th>
            </tr>
          </thead>
          <tbody>
            {PATH_EXAMPLES.map(([path, key]) => (
              <tr key={path} className="align-top">
                <td className="border p-2">
                  <code className="font-mono whitespace-nowrap">{path}</code>
                </td>
                <td className="border p-2">
                  <Trans
                    i18nKey={key}
                    components={{ c: <code className="font-mono" /> }}
                  />
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </PopoverContent>
    </Popover>
  );
}

/** The link to where a preset's keys are made, in a new tab as Render's. */
function KeysLink({ href, children }: { href: string; children?: ReactNode }) {
  return (
    <a
      href={href}
      target="_blank"
      rel="noopener noreferrer"
      className="text-foreground underline underline-offset-4"
    >
      {children}
    </a>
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

/** A Summary section: its title and Edit, over bordered label/value rows. */
function SummarySection({
  title,
  editLabel,
  onEdit,
  rows,
}: {
  title: string;
  editLabel: string;
  onEdit: () => void;
  rows: readonly (readonly [string, string])[];
}) {
  const { t } = useTranslations();
  return (
    <section>
      <div className="mb-1 flex items-center justify-between gap-4">
        <h3 className="text-muted-foreground text-xs">{title}</h3>
        <Button
          type="button"
          variant="ghost"
          size="sm"
          aria-label={editLabel}
          onClick={onEdit}
        >
          {t("sandboxGroups.credEdit")}
        </Button>
      </div>
      <CredentialDetailRows rows={rows} className="text-sm" />
    </section>
  );
}

/** A label and its value per row, in a bordered list: the Summary's sections
 *  and the version history's configuration, as Render draws both. */
export function CredentialDetailRows({
  rows,
  className,
}: {
  rows: readonly (readonly [label: string, value: string, mono?: boolean])[];
  className?: string;
}) {
  return (
    <dl className={cn("divide-y rounded-md border", className)}>
      {rows.map(([label, value, mono]) => (
        <div key={label} className="flex gap-4 px-4 py-2.5">
          <dt className="text-muted-foreground w-28 shrink-0">{label}</dt>
          <dd
            className={cn(
              "min-w-0 [overflow-wrap:anywhere]",
              mono && "font-mono",
            )}
          >
            {value}
          </dd>
        </div>
      ))}
    </dl>
  );
}
