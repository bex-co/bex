import type { TranslationEntry } from "@/i18n";

const esCapabilities: Record<string, TranslationEntry> = {
  "capabilities.reasonCanCreate": {
    message:
      "Tu rol no puede hacer este cambio. Pregunta a un administrador del espacio de trabajo.",
    description:
      "Tooltip/hint on a create-gated service, environment, or datastore control for a member without can_create",
  },
  "capabilities.reasonCanOperate": {
    message:
      "Tu rol solo puede ver este servicio. Pide a un administrador del espacio de trabajo que haga los cambios.",
    description:
      "Tooltip/hint on an operate-gated lifecycle control (e.g. a service restart) for a viewer without can_operate",
  },
  "capabilities.reasonCanViewSensitive": {
    message:
      "Tu rol no puede revelar valores secretos. Pregunta a un administrador del espacio de trabajo.",
    description:
      "Tooltip on a reveal control (connection string, env value) for a member without can_view_sensitive",
  },
  "capabilities.reasonCanManageBilling": {
    message:
      "Tu rol no puede administrar la facturación. Pregunta a un administrador del espacio de trabajo o a un miembro de facturación.",
    description:
      "Tooltip on a billing control for a member without can_manage_billing",
  },
  "capabilities.reasonCanViewBilling": {
    message:
      "Tu rol no puede ver los detalles de facturación. Pregunta a un administrador del espacio de trabajo.",
    description:
      "Why a member without can_view_billing (a Contributor or a Viewer, as on Render) sees no billing page, nav entry or figures",
  },
  "capabilities.reasonCanViewActivity": {
    message:
      "Tu rol no puede ver los eventos, despliegues ni métricas de los servicios. Pregunta a un administrador del espacio de trabajo.",
    description:
      "Why a member without can_view_activity (a Billing member, as on Render) sees no service events, deploys or metrics: the reason on those pages and panels, whose nav entries are hidden",
  },
  "capabilities.reasonCanViewLogs": {
    message:
      "Tu rol no puede ver los logs. Pregunta a un administrador del espacio de trabajo.",
    description:
      "Why a member without can_view_logs (a Viewer or a Billing member, as on Render) sees no logs: the reason on the Logs pages and panels, whose nav entries are hidden",
  },
  "capabilities.roleDeniedTitle": {
    message: "No disponible para tu rol",
    description:
      "Title above the role's reason (capabilities.reasonCanViewActivity or capabilities.reasonCanViewLogs) where a page or panel of service events, deploys, metrics or logs would be",
  },
  "capabilities.reasonCanManage": {
    message:
      "Tu rol no puede administrar miembros. Pregunta a un administrador del espacio de trabajo.",
    description:
      "Tooltip on a member-management control for a member without can_manage",
  },
  "capabilities.actionDenied": {
    message:
      "Tu rol no puede realizar esta acción. Pregunta a un administrador del espacio de trabajo.",
    description:
      "Tooltip on a service/deploy action refused by the server action decision",
  },
  "capabilities.actionAdminOnly": {
    message: "Esta acción está limitada a los administradores.",
    description:
      "Tooltip on an action refused to a non-admin in a protected environment: Suspend or Resume, per resource and in bulk (Render's copy, w4/m578); a datastore's connection-info reveal and IP rules, and an environment group's variables, secret files, links and Delete (w4/m594)",
  },
  "capabilities.actionPrimaryOnly": {
    message:
      "Esta acción se aplica a la base de datos principal, no a una réplica de lectura.",
    description:
      "Tooltip on a read replica row's Suspend, Resume, Delete, credentials or IP-rules action: the verb applies to the primary Postgres only (primary_only, POSTGRES_REPLICA_PRIMARY_ONLY)",
  },
  "capabilities.actionUnavailable": {
    message:
      "El servidor no pudo confirmar esta acción en este momento. Inténtalo de nuevo.",
    description:
      "Tooltip when an action projection is unavailable or returned an unknown outcome",
  },
  "capabilities.actionChecking": {
    message: "Comprobando si puedes realizar esta acción…",
    description:
      "Tooltip while a service/deploy action decision is still loading",
  },
  "capabilities.blockedProtectedConfirmation": {
    message:
      "Este recurso protegido necesita una confirmación adicional antes de poder ejecutar esta acción.",
    description: "Blocked reason for protected_confirmation_required",
  },
  "capabilities.blockedSuspended": {
    message:
      "No disponible mientras el servicio está suspendido. Reanúdalo primero.",
    description: "Blocked reason for suspended precondition",
  },
  "capabilities.blockedNotSuspended": {
    message:
      "Este recurso ya está en ejecución, así que no hay nada que reanudar.",
    description: "Blocked reason for not_suspended precondition",
  },
  "capabilities.blockedNoActiveDeploy": {
    message: "No hay ningún despliegue activo que cancelar en este momento.",
    description: "Blocked reason for no_active_deploy",
  },
  "capabilities.blockedNoActiveRun": {
    message: "No hay ninguna ejecución activa que cancelar en este momento.",
    description: "Blocked reason for no_active_run",
  },
  "capabilities.blockedNoEligibleRollbackTarget": {
    message: "Ningún despliegue anterior es apto como destino de reversión.",
    description: "Blocked reason for no_eligible_rollback_target",
  },
  "capabilities.blockedBillingBlocked": {
    message:
      "La facturación necesita atención antes de poder ejecutar esta acción. Resuélvelo en Facturación.",
    description: "Blocked reason for billing_blocked",
  },
  "capabilities.blockedExpired": {
    message:
      "El plan gratuito venció, por lo que este recurso sigue suspendido. Cambia a un plan de pago para reanudarlo.",
    description: "Blocked reason for expired precondition",
  },
  "capabilities.blockedRecoveryFailed": {
    message:
      "La recuperación de esta base de datos falló, por lo que permanece en este estado hasta que se elimine. Elimínala e inicia una nueva recuperación.",
    description: "Blocked reason for recovery_failed precondition",
  },
  "capabilities.blockedFreeHoursExhausted": {
    message:
      "Este espacio de trabajo agotó sus horas de instancia gratuitas del mes, por lo que este servicio sigue suspendido. Los servicios gratuitos se reanudan el próximo mes, o cambia a un plan de pago para ejecutarlo ahora.",
    description: "Blocked reason for free_hours_exhausted precondition",
  },
  "capabilities.blockedBandwidthExhausted": {
    message:
      "Este espacio de trabajo agotó el ancho de banda incluido del mes, por lo que este servicio sigue suspendido. Los servicios se reanudan el próximo mes, o agrega un método de pago para ejecutarlos ahora.",
    description: "Blocked reason for bandwidth_exhausted precondition",
  },
  "capabilities.blockedHighEgress": {
    message:
      "Este servicio web gratuito envió un volumen inusualmente alto de tráfico a internet, por lo que sigue suspendido. Mejora su plan de cómputo para ejecutarlo.",
    description: "Blocked reason for high_egress precondition",
  },
  "capabilities.blockedPaidPlanRequired": {
    message:
      "El acceso Shell requiere un plan de cómputo de pago. Los servicios gratuitos no tienen SSH ni shell.",
    description: "Blocked reason for paid_plan_required precondition",
  },
  "capabilities.blockedNoRunningInstance": {
    message:
      "El servicio aún no tiene ninguna instancia en ejecución. Espera a que el despliegue actual se publique.",
    description: "Blocked reason for no_running_instance precondition",
  },
  "capabilities.blockedNoSuccessfulBuild": {
    message:
      "Aún no se detectó ninguna compilación exitosa. Espera a que el primer despliegue se publique.",
    description: "Blocked reason for no_successful_build precondition",
  },
  "capabilities.blockedUnavailable": {
    message:
      "El servidor no pudo confirmar esta acción en este momento. Inténtalo de nuevo.",
    description: "Blocked reason for unavailable precondition",
  },
  "capabilities.blockedGeneric": {
    message:
      "El servidor no permite esta acción en este momento. Inténtalo de nuevo.",
    description: "Fallback blocked reason",
  },
  "capabilities.grantUnavailable": {
    message:
      "No se pudieron actualizar los permisos. Inténtalo de nuevo; esto no es un cambio de rol.",
    description:
      "Recovery copy when a capability grant check fails or is stale (m144)",
  },
  "capabilities.grantStale": {
    message:
      "Los permisos necesitan actualizarse antes de poder ejecutar esta acción.",
    description:
      "Copy when a capability answer is older than the freshness bound",
  },
};

export default esCapabilities;
