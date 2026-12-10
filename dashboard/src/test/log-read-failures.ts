import { ServerError } from "@apollo/client/errors";
import { codedGraphQLError } from "./mocks/apollo";

/** A transport answer that never reached GraphQL: a gateway's, or the rate limiter's. */
export function transportError(status: number): ServerError {
  return new ServerError(
    `Response not successful: Received status code ${status}`,
    { response: new Response(null, { status }), bodyText: "" },
  );
}

/** Render's title over every failed log read, in English and Chinese (w4/821). */
export const LOG_READ_FAILURE_TITLE = {
  en: "Something went wrong while loading your logs",
  zh: "加载日志时出了问题",
};

/**
 * Each failed log read Render's explorer names, as bex-api or the transport
 * answers it, with Render's sentence for it in English and its Chinese
 * (its dashboard bundle's `Logs-*.js`, read 2026-12-10; w4/821).
 */
export const LOG_READ_FAILURES: {
  name: string;
  error: () => Error;
  en: string;
  zh: string;
}[] = [
  {
    name: "a timed-out search",
    error: () => codedGraphQLError("QUERY_TIMEOUT"),
    en: "Your search timed out. Try narrowing the time range.",
    zh: "你的搜索已超时。请尝试缩小时间范围。",
  },
  {
    name: "no log source",
    error: () => codedGraphQLError("logs_unavailable"),
    en: "Logs are temporarily unavailable. Try again in a few minutes.",
    zh: "日志暂时不可用。请几分钟后再试。",
  },
  {
    name: "a gateway's 503",
    error: () => transportError(503),
    en: "Logs are temporarily unavailable. Try again in a few minutes.",
    zh: "日志暂时不可用。请几分钟后再试。",
  },
  {
    name: "a resource that is gone",
    error: () => codedGraphQLError("NOT_FOUND"),
    en: "This resource no longer exists, so it has no logs to show.",
    zh: "此资源已不存在，因此没有可显示的日志。",
  },
  {
    name: "a refused read",
    error: () => codedGraphQLError("FORBIDDEN"),
    en: "You don't have permission to view these logs.",
    zh: "你没有查看这些日志的权限。",
  },
  {
    name: "the rate limiter's 429",
    error: () => transportError(429),
    en: "Too many log requests. Wait a moment, then try again.",
    zh: "日志请求过多。请稍等片刻，然后重试。",
  },
  {
    name: "any other refusal",
    error: () =>
      codedGraphQLError("INVALID_ARGUMENT", {}, "bad request: text: bad regex"),
    en: "Text: bad regex",
    zh: "Text: bad regex",
  },
];
