const esCapabilities: Record<string, string> = {
  "capabilities.reasonCanCreate":
    "Tu rol no puede hacer este cambio. Pregunta a un administrador del espacio de trabajo.",
  "capabilities.reasonCanOperate":
    "Tu rol solo puede ver este servicio. Pide a un administrador del espacio de trabajo que haga los cambios.",
  "capabilities.reasonCanViewSensitive":
    "Tu rol no puede revelar valores secretos. Pregunta a un administrador del espacio de trabajo.",
  "capabilities.reasonCanManageBilling":
    "Tu rol no puede administrar la facturación. Pregunta a un administrador del espacio de trabajo o a un miembro de facturación.",
  "capabilities.reasonCanViewBilling":
    "Tu rol no puede ver los detalles de facturación. Pregunta a un administrador del espacio de trabajo.",
  "capabilities.reasonCanViewActivity":
    "Tu rol no puede ver los eventos, despliegues ni métricas de los servicios. Pregunta a un administrador del espacio de trabajo.",
  "capabilities.reasonCanViewLogs":
    "Tu rol no puede ver los logs. Pregunta a un administrador del espacio de trabajo.",
  "capabilities.roleDeniedTitle": "No disponible para tu rol",
  "capabilities.reasonCanManage":
    "Tu rol no puede administrar miembros. Pregunta a un administrador del espacio de trabajo.",
  "capabilities.actionDenied":
    "Tu rol no puede realizar esta acción. Pregunta a un administrador del espacio de trabajo.",
  "capabilities.actionAdminOnly":
    "Esta acción está limitada a los administradores.",
  "capabilities.actionPrimaryOnly":
    "Esta acción se aplica a la base de datos principal, no a una réplica de lectura.",
  "capabilities.actionUnavailable":
    "El servidor no pudo confirmar esta acción en este momento. Inténtalo de nuevo.",
  "capabilities.actionChecking": "Comprobando si puedes realizar esta acción…",
  "capabilities.blockedProtectedConfirmation":
    "Este recurso protegido necesita una confirmación adicional antes de poder ejecutar esta acción.",
  "capabilities.blockedSuspended":
    "No disponible mientras el servicio está suspendido. Reanúdalo primero.",
  "capabilities.blockedNotSuspended":
    "Este recurso ya está en ejecución, así que no hay nada que reanudar.",
  "capabilities.blockedNoActiveDeploy":
    "No hay ningún despliegue activo que cancelar en este momento.",
  "capabilities.blockedNoActiveRun":
    "No hay ninguna ejecución activa que cancelar en este momento.",
  "capabilities.blockedNoEligibleRollbackTarget":
    "Ningún despliegue anterior es apto como destino de reversión.",
  "capabilities.blockedBillingBlocked":
    "La facturación necesita atención antes de poder ejecutar esta acción. Resuélvelo en Facturación.",
  "capabilities.blockedExpired":
    "El plan gratuito venció, por lo que este recurso sigue suspendido. Cambia a un plan de pago para reanudarlo.",
  "capabilities.blockedRecoveryFailed":
    "La recuperación de esta base de datos falló, por lo que permanece en este estado hasta que se elimine. Elimínala e inicia una nueva recuperación.",
  "capabilities.blockedFreeHoursExhausted":
    "Este espacio de trabajo agotó sus horas de instancia gratuitas del mes, por lo que este servicio sigue suspendido. Los servicios gratuitos se reanudan el próximo mes, o cambia a un plan de pago para ejecutarlo ahora.",
  "capabilities.blockedBandwidthExhausted":
    "Este espacio de trabajo agotó el ancho de banda incluido del mes, por lo que este servicio sigue suspendido. Los servicios se reanudan el próximo mes, o agrega un método de pago para ejecutarlos ahora.",
  "capabilities.blockedHighEgress":
    "Este servicio web gratuito envió un volumen inusualmente alto de tráfico a internet, por lo que sigue suspendido. Mejora su plan de cómputo para ejecutarlo.",
  "capabilities.blockedPaidPlanRequired":
    "El acceso Shell requiere un plan de cómputo de pago. Los servicios gratuitos no tienen SSH ni shell.",
  "capabilities.blockedScalePlanRequired":
    "Las reglas de IP de entrada para servicios web y sitios estáticos requieren el plan Scale o superior.",
  "capabilities.blockedNoRunningInstance":
    "Este servicio aún no tiene ningún despliegue publicado. Despliégalo primero o espera a que se publique un despliegue en curso.",
  "capabilities.blockedNoSuccessfulBuild":
    "Aún no se detectó ninguna compilación exitosa. Espera a que el primer despliegue se publique.",
  "capabilities.blockedBuildSourceNotBuilt":
    "La fuente de compilación de este servicio aún no se ha compilado. Compílala primero.",
  "capabilities.blockedDiskAttached":
    "Este servicio ya tiene un disco. Un servicio solo puede tener uno.",
  "capabilities.blockedMultipleInstances":
    "Los servicios con un disco persistente solo pueden ejecutar una instancia. Reduce la escala a 1 instancia antes de añadir un disco.",
  "capabilities.blockedAutoscalingEnabled":
    "Los servicios con un disco persistente no pueden usar escalado automático. Desactiva el escalado automático antes de añadir un disco.",
  "capabilities.blockedDiskRestoreInProgress":
    "Ya se está restaurando una instantánea en este disco. Espera a que termine esa restauración.",
  "capabilities.blockedUnavailable":
    "El servidor no pudo confirmar esta acción en este momento. Inténtalo de nuevo.",
  "capabilities.blockedGeneric":
    "El servidor no permite esta acción en este momento. Inténtalo de nuevo.",
  "capabilities.grantUnavailable":
    "No se pudieron actualizar los permisos. Inténtalo de nuevo; esto no es un cambio de rol.",
  "capabilities.grantStale":
    "Los permisos necesitan actualizarse antes de poder ejecutar esta acción.",
};

export default esCapabilities;
