import {
  createContext,
  useContext,
  useEffect,
  useRef,
  useState,
  type ComponentPropsWithRef,
  type ReactNode,
} from "react";
import { FlowType, instanceOfUiText, type UiText } from "@ory/client-fetch";
import {
  useComponents,
  useOryFlow,
  useOryFormBusy,
  type OryFormRootProps,
  type OryMessageRootProps,
  type OryNodeLabelProps,
} from "@ory/elements-react";
import { getOryComponents } from "@ory/elements-react/theme";
import { focusRefusedField } from "@/common/lib/focus-refused-field";

// What Ory's forms leave out when Kratos refuses a submit (w28-routine/010):
// the message is announced, its field says that it is the wrong one and why,
// and the keyboard is in that field.

const OryLabel = getOryComponents().Node.Label;

const FORM_MESSAGES_ID = "ory-form-messages";

/** Kratos's refusals of one field that it puts on the form, by message id. */
const refusedFieldByMessageId: Partial<Record<number, string>> = {
  4000006: "password",
  4000008: "totp_code",
  4000016: "lookup_secret",
  4010008: "code",
  4040003: "code",
  4060006: "code",
  4070006: "code",
};

const isError = (message: UiText) => message.type === "error";

/**
 * Messages a screen reader reads out as they arrive. Each of Kratos's answers
 * draws them anew: a second refusal in the same words would otherwise change
 * nothing on the page, and nothing would be read.
 */
function Announced({
  id,
  messages,
  className,
  children,
}: {
  id: string;
  messages: UiText[];
  className: string;
  children: ReactNode;
}) {
  const { flow } = useOryFlow();
  const [answer, setAnswer] = useState({ flow, count: 0 });
  if (answer.flow !== flow) setAnswer({ flow, count: answer.count + 1 });
  return (
    <section
      key={answer.count}
      id={id}
      role={messages.some(isError) ? "alert" : "status"}
      className={className}
    >
      {children}
    </section>
  );
}

/** The form's own messages (`Message.Root`), in Ory's element and place. */
export function FormMessages({ children }: OryMessageRootProps) {
  const { flow } = useOryFlow();
  if (!children || (Array.isArray(children) && children.length === 0))
    return null;
  return (
    <Announced
      id={FORM_MESSAGES_ID}
      messages={flow.ui.messages ?? []}
      className="text-left"
    >
      {children}
    </Announced>
  );
}

type FieldRefusal = Pick<
  ComponentPropsWithRef<"input">,
  "aria-invalid" | "aria-describedby"
>;

const FieldRefusalContext = createContext<FieldRefusal>({});

/** For the input inside a `FieldLabel`: that it was refused, and the message. */
// eslint-disable-next-line react-refresh/only-export-components -- the hook of the component below
export const useFieldRefusal = () => useContext(FieldRefusalContext);

/**
 * Ory's label (`Node.Label`), which draws a field's messages under its input
 * and links them to nothing: here they are announced, and the input names them
 * through `useFieldRefusal`.
 */
export function FieldLabel({
  node,
  fieldError,
  children,
  ...props
}: OryNodeLabelProps) {
  const { flow } = useOryFlow();
  const { Message } = useComponents();
  const { name } = node.attributes;
  const messagesId = `${name}-messages`;
  const messages =
    fieldError && instanceOfUiText(fieldError)
      ? [...node.messages, fieldError]
      : node.messages;
  const refusedOnForm = flow.ui.messages?.some(
    ({ id }) => refusedFieldByMessageId[id] === name,
  );
  const describedBy = [
    refusedOnForm && FORM_MESSAGES_ID,
    messages.length > 0 && messagesId,
  ].filter(Boolean);
  const refusal: FieldRefusal = {
    "aria-invalid": refusedOnForm || messages.some(isError) || undefined,
    "aria-describedby": describedBy.join(" ") || undefined,
  };
  return (
    <OryLabel {...props} node={{ ...node, messages: [] }}>
      <FieldRefusalContext value={refusal}>{children}</FieldRefusalContext>
      {messages.length > 0 ? (
        <Announced
          id={messagesId}
          messages={messages}
          className="flex flex-col gap-1"
        >
          {messages.map((message) => (
            <Message.Content key={message.id} message={message} />
          ))}
        </Announced>
      ) : null}
    </OryLabel>
  );
}

/** The field to correct: the refused one, else sign-in's password, which a
 *  submit empties, else the step's first. */
function fieldToCorrect(form: HTMLFormElement, flowType: FlowType) {
  const password =
    flowType === FlowType.Login
      ? form.querySelector<HTMLElement>('input[name="password"]')
      : null;
  return (
    form.querySelector<HTMLElement>('input[aria-invalid="true"]') ??
    password ??
    form.querySelector<HTMLElement>('input:not([type="hidden"])')
  );
}

/**
 * The auth forms' root: Ory's without its `noValidate`, so that `required` and
 * `type="email"` from `AuthNodeInput` surface native validation feedback; with
 * it an empty password login submits silently.
 *
 * After a refused submit the focus is in the field to correct. A page can draw
 * two of these (the provider buttons are a form of their own), so only the one
 * that was submitted moves it; the provider buttons', which has no field,
 * gives it back to the button.
 */
export function AuthFormRoot({
  children,
  onSubmit,
  action,
  method,
}: OryFormRootProps) {
  const {
    flowType,
    formState: { isSubmitting },
  } = useOryFlow();
  const busy = useOryFormBusy();
  const submitted = useRef<{
    form: HTMLFormElement;
    focused: HTMLElement | null;
  }>(null);

  useEffect(() => {
    if (isSubmitting || !submitted.current) return;
    const { form, focused } = submitted.current;
    submitted.current = null;
    focusRefusedField(fieldToCorrect(form, flowType) ?? focused, focused);
  }, [isSubmitting, flowType]);

  return (
    <form
      aria-busy={busy ? true : undefined}
      data-busy={busy}
      onSubmit={(event) => {
        submitted.current = {
          form: event.currentTarget,
          focused: document.activeElement as HTMLElement | null,
        };
        onSubmit?.(event);
      }}
      action={action}
      method={method}
      className="grid gap-8"
    >
      {children}
    </form>
  );
}
