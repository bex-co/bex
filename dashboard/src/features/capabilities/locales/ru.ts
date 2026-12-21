import type { TranslationEntry } from "@/i18n";

const ruCapabilities: Record<string, TranslationEntry> = {
  "capabilities.reasonCanCreate": {
    message:
      "Ваша роль не позволяет внести это изменение. Обратитесь к администратору рабочего пространства.",
    description:
      "Tooltip/hint on a create-gated service, environment, or datastore control for a member without can_create",
  },
  "capabilities.reasonCanOperate": {
    message:
      "Ваша роль позволяет только просматривать этот сервис. Попросите администратора рабочего пространства внести изменения.",
    description:
      "Tooltip/hint on an operate-gated lifecycle control (e.g. a service restart) for a viewer without can_operate",
  },
  "capabilities.reasonCanViewSensitive": {
    message:
      "Ваша роль не позволяет раскрывать значения секретов. Обратитесь к администратору рабочего пространства.",
    description:
      "Tooltip on a reveal control (connection string, env value) for a member without can_view_sensitive",
  },
  "capabilities.reasonCanManageBilling": {
    message:
      "Ваша роль не позволяет управлять оплатой. Обратитесь к администратору рабочего пространства или участнику, отвечающему за оплату.",
    description:
      "Tooltip on a billing control for a member without can_manage_billing",
  },
  "capabilities.reasonCanViewBilling": {
    message:
      "Ваша роль не позволяет просматривать сведения об оплате. Обратитесь к администратору рабочего пространства.",
    description:
      "Why a member without can_view_billing (a Contributor or a Viewer, as on Render) sees no billing page, nav entry or figures",
  },
  "capabilities.reasonCanViewActivity": {
    message:
      "Ваша роль не позволяет просматривать события, деплои и метрики сервисов. Обратитесь к администратору рабочего пространства.",
    description:
      "Why a member without can_view_activity (a Billing member, as on Render) sees no service events, deploys or metrics: the reason on those pages and panels, whose nav entries are hidden",
  },
  "capabilities.reasonCanViewLogs": {
    message:
      "Ваша роль не позволяет просматривать логи. Обратитесь к администратору рабочего пространства.",
    description:
      "Why a member without can_view_logs (a Viewer or a Billing member, as on Render) sees no logs: the reason on the Logs pages and panels, whose nav entries are hidden",
  },
  "capabilities.roleDeniedTitle": {
    message: "Недоступно для вашей роли",
    description:
      "Title above the role's reason (capabilities.reasonCanViewActivity or capabilities.reasonCanViewLogs) where a page or panel of service events, deploys, metrics or logs would be",
  },
  "capabilities.reasonCanManage": {
    message:
      "Ваша роль не позволяет управлять участниками. Обратитесь к администратору рабочего пространства.",
    description:
      "Tooltip on a member-management control for a member without can_manage",
  },
  "capabilities.actionDenied": {
    message:
      "Ваша роль не позволяет выполнить это действие. Обратитесь к администратору рабочего пространства.",
    description:
      "Tooltip on a service/deploy action refused by the server action decision",
  },
  "capabilities.actionAdminOnly": {
    message: "Это действие доступно только администраторам.",
    description:
      "Tooltip on an action refused to a non-admin in a protected environment: Suspend or Resume, per resource and in bulk (Render's copy, w4/m578); a datastore's connection-info reveal and IP rules, and an environment group's variables, secret files, links and Delete (w4/m594)",
  },
  "capabilities.actionPrimaryOnly": {
    message:
      "Это действие применяется к основной базе данных, а не к реплике для чтения.",
    description:
      "Tooltip on a read replica row's Suspend, Resume, Delete, credentials or IP-rules action: the verb applies to the primary Postgres only (primary_only, POSTGRES_REPLICA_PRIMARY_ONLY)",
  },
  "capabilities.actionUnavailable": {
    message:
      "Сервер сейчас не смог подтвердить это действие. Повторите попытку.",
    description:
      "Tooltip when an action projection is unavailable or returned an unknown outcome",
  },
  "capabilities.actionChecking": {
    message: "Проверяем, можете ли вы выполнить это действие…",
    description:
      "Tooltip while a service/deploy action decision is still loading",
  },
  "capabilities.blockedProtectedConfirmation": {
    message:
      "Для этого защищённого ресурса перед выполнением действия нужно дополнительное подтверждение.",
    description: "Blocked reason for protected_confirmation_required",
  },
  "capabilities.blockedSuspended": {
    message: "Недоступно, пока сервис приостановлен. Сначала возобновите его.",
    description: "Blocked reason for suspended precondition",
  },
  "capabilities.blockedNotSuspended": {
    message: "Этот ресурс уже работает, возобновлять нечего.",
    description: "Blocked reason for not_suspended precondition",
  },
  "capabilities.blockedNoActiveDeploy": {
    message: "Сейчас нет активного деплоя, который можно отменить.",
    description: "Blocked reason for no_active_deploy",
  },
  "capabilities.blockedNoActiveRun": {
    message: "Сейчас нет активного запуска, который можно отменить.",
    description: "Blocked reason for no_active_run",
  },
  "capabilities.blockedNoEligibleRollbackTarget": {
    message: "Нет более раннего деплоя, на который можно выполнить откат.",
    description: "Blocked reason for no_eligible_rollback_target",
  },
  "capabilities.blockedBillingBlocked": {
    message:
      "Прежде чем выполнить это действие, нужно разобраться с оплатой. Решите вопрос в разделе «Оплата».",
    description: "Blocked reason for billing_blocked",
  },
  "capabilities.blockedExpired": {
    message:
      "Срок бесплатного плана истёк, поэтому ресурс остаётся приостановленным. Перейдите на платный план, чтобы возобновить его.",
    description: "Blocked reason for expired precondition",
  },
  "capabilities.blockedRecoveryFailed": {
    message:
      "Восстановление этой базы данных не удалось, поэтому она остаётся в этом состоянии до удаления. Удалите её и начните новое восстановление.",
    description: "Blocked reason for recovery_failed precondition",
  },
  "capabilities.blockedFreeHoursExhausted": {
    message:
      "Рабочая область израсходовала бесплатные часы инстансов за месяц, поэтому сервис остаётся приостановленным. Бесплатные сервисы возобновятся в следующем месяце, или перейдите на платный план, чтобы запустить его сейчас.",
    description: "Blocked reason for free_hours_exhausted precondition",
  },
  "capabilities.blockedBandwidthExhausted": {
    message:
      "Рабочая область израсходовала включённую в план пропускную способность за месяц, поэтому сервис остаётся приостановленным. Сервисы возобновятся в следующем месяце, или добавьте способ оплаты, чтобы запустить их сейчас.",
    description: "Blocked reason for bandwidth_exhausted precondition",
  },
  "capabilities.blockedHighEgress": {
    message:
      "Этот бесплатный веб-сервис отправил в интернет необычно большой объём трафика, поэтому остаётся приостановленным. Повысьте его тариф вычислений, чтобы запустить его.",
    description: "Blocked reason for high_egress precondition",
  },
  "capabilities.blockedPaidPlanRequired": {
    message:
      "Для доступа к консоли нужен платный вычислительный план. На бесплатных сервисах нет SSH и консоли.",
    description: "Blocked reason for paid_plan_required precondition",
  },
  "capabilities.blockedNoRunningInstance": {
    message:
      "У сервиса пока нет запущенного инстанса. Дождитесь, пока текущий деплой станет активным.",
    description: "Blocked reason for no_running_instance precondition",
  },
  "capabilities.blockedNoSuccessfulBuild": {
    message:
      "Успешная сборка ещё не обнаружена. Дождитесь, пока первый деплой станет активным.",
    description: "Blocked reason for no_successful_build precondition",
  },
  "capabilities.blockedUnavailable": {
    message:
      "Сервер сейчас не смог подтвердить это действие. Повторите попытку.",
    description: "Blocked reason for unavailable precondition",
  },
  "capabilities.blockedGeneric": {
    message: "Сервер сейчас не разрешает это действие. Повторите попытку.",
    description: "Fallback blocked reason",
  },
  "capabilities.grantUnavailable": {
    message:
      "Не удалось обновить разрешения. Повторите попытку — это не изменение роли.",
    description:
      "Recovery copy when a capability grant check fails or is stale (m144)",
  },
  "capabilities.grantStale": {
    message: "Перед выполнением этого действия нужно обновить разрешения.",
    description:
      "Copy when a capability answer is older than the freshness bound",
  },
};

export default ruCapabilities;
