const ptCapabilities: Record<string, string> = {
  "capabilities.reasonCanCreate":
    "Sua função não pode fazer esta alteração. Peça a um administrador do workspace.",
  "capabilities.reasonCanOperate":
    "Sua função só pode visualizar este serviço. Peça a um administrador do workspace para fazer alterações.",
  "capabilities.reasonCanViewSensitive":
    "Sua função não pode revelar valores secretos. Peça a um administrador do workspace.",
  "capabilities.reasonCanManageBilling":
    "Sua função não pode gerenciar o faturamento. Peça a um administrador do workspace ou a um membro de faturamento.",
  "capabilities.reasonCanViewBilling":
    "Sua função não pode ver os detalhes de faturamento. Peça a um administrador do workspace.",
  "capabilities.reasonCanViewActivity":
    "Sua função não pode ver eventos, deploys nem métricas dos serviços. Peça a um administrador do workspace.",
  "capabilities.reasonCanViewLogs":
    "Sua função não pode ver logs. Peça a um administrador do workspace.",
  "capabilities.roleDeniedTitle": "Indisponível para sua função",
  "capabilities.reasonCanManage":
    "Sua função não pode gerenciar membros. Peça a um administrador do workspace.",
  "capabilities.actionDenied":
    "Sua função não pode executar esta ação. Peça a um administrador do workspace.",
  "capabilities.actionAdminOnly": "Esta ação é restrita a administradores.",
  "capabilities.actionPrimaryOnly":
    "Esta ação se aplica ao banco de dados principal, não a uma réplica de leitura.",
  "capabilities.actionUnavailable":
    "O servidor não conseguiu confirmar esta ação no momento. Tente novamente.",
  "capabilities.actionChecking": "Verificando se você pode executar esta ação…",
  "capabilities.blockedProtectedConfirmation":
    "Este recurso protegido precisa de uma confirmação extra antes de esta ação poder ser executada.",
  "capabilities.blockedSuspended":
    "Indisponível enquanto o serviço está suspenso. Retome-o primeiro.",
  "capabilities.blockedNotSuspended":
    "Este recurso já está em execução, então não há nada para retomar.",
  "capabilities.blockedNoActiveDeploy":
    "Não há nenhum deploy ativo para cancelar no momento.",
  "capabilities.blockedNoActiveRun":
    "Não há nenhuma execução ativa para cancelar no momento.",
  "capabilities.blockedNoEligibleRollbackTarget":
    "Nenhum deploy anterior é elegível como destino de rollback.",
  "capabilities.blockedBillingBlocked":
    "O faturamento precisa de atenção antes de esta ação poder ser executada. Resolva em Faturamento.",
  "capabilities.blockedExpired":
    "O plano gratuito expirou, por isso este recurso permanece suspenso. Mude para um plano pago para retomá-lo.",
  "capabilities.blockedRecoveryFailed":
    "A recuperação deste banco de dados falhou, por isso ele permanece neste estado até ser excluído. Exclua-o e inicie uma nova recuperação.",
  "capabilities.blockedFreeHoursExhausted":
    "Este workspace usou suas horas de instância gratuitas do mês, por isso este serviço permanece suspenso. Serviços gratuitos são retomados no próximo mês, ou mude para um plano pago para executá-lo agora.",
  "capabilities.blockedBandwidthExhausted":
    "Este workspace usou a largura de banda incluída do mês, por isso este serviço permanece suspenso. Os serviços são retomados no próximo mês, ou adicione um método de pagamento para executá-los agora.",
  "capabilities.blockedHighEgress":
    "Este serviço web gratuito enviou um volume anormalmente alto de tráfego para a internet pública, por isso permanece suspenso. Faça upgrade do plano de computação para executá-lo.",
  "capabilities.blockedPaidPlanRequired":
    "O acesso ao shell exige um plano de computação pago. Serviços gratuitos não têm SSH nem shell.",
  "capabilities.blockedScalePlanRequired":
    "As regras de IP de entrada para serviços web e sites estáticos exigem o plano Scale ou superior.",
  "capabilities.blockedNoRunningInstance":
    "Este serviço ainda não tem nenhum deploy no ar. Faça um deploy primeiro ou aguarde até que um deploy em andamento entre no ar.",
  "capabilities.blockedNoSuccessfulBuild":
    "Nenhum build bem-sucedido foi detectado ainda. Aguarde a publicação do primeiro deploy.",
  "capabilities.blockedBuildSourceNotBuilt":
    "A fonte de build deste serviço ainda não foi compilada. Faça o build dela primeiro.",
  "capabilities.blockedDiskAttached":
    "Este serviço já tem um disco. Um serviço só pode ter um.",
  "capabilities.blockedMultipleInstances":
    "Serviços com disco persistente podem executar apenas uma instância. Reduza para 1 instância antes de adicionar um disco.",
  "capabilities.blockedAutoscalingEnabled":
    "Serviços com disco persistente não podem usar escalonamento automático. Desative o escalonamento automático antes de adicionar um disco.",
  "capabilities.blockedDiskRestoreInProgress":
    "Um snapshot já está sendo restaurado neste disco. Aguarde o fim dessa restauração.",
  "capabilities.blockedUnavailable":
    "O servidor não conseguiu confirmar esta ação no momento. Tente novamente.",
  "capabilities.blockedGeneric":
    "O servidor não está permitindo esta ação no momento. Tente novamente.",
  "capabilities.grantUnavailable":
    "Não foi possível atualizar as permissões. Tente novamente — isto não é uma mudança de função.",
  "capabilities.grantStale":
    "As permissões precisam ser atualizadas antes de esta ação poder ser executada.",
};

export default ptCapabilities;
