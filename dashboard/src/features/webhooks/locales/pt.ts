const ptWebhooks: Record<string, string> = {
  "webhooks.title": "Webhooks",
  "webhooks.description":
    "Envie notificações de eventos assinadas (deploys, suspensões, reinicializações, escalonamento) para os seus próprios endpoints — sem polling. O segredo de assinatura de cada webhook fica nas configurações dele.",
  "webhooks.colEndpoint": "Endpoint",
  "webhooks.colEvents": "Eventos",
  "webhooks.colEnabled": "Ativado",
  "webhooks.colLatest": "Última entrega",
  "webhooks.searchEndpoints": "Buscar webhooks",
  "webhooks.searchEndpointsHelp": "Busque por nome, destino ou evento",
  "webhooks.searchEndpointsEmpty": "Nenhum webhook corresponde à sua busca.",
  "webhooks.emptyTitle": "Nenhum webhook",
  "webhooks.emptyBody":
    "Adicione um endpoint para ser notificado quando seus serviços fizerem deploy, reiniciarem ou escalarem.",
  "webhooks.forbiddenTitle": "Não autorizado",
  "webhooks.forbiddenBody":
    "Você não tem permissão para ver os webhooks deste workspace.",
  "webhooks.errorTitle": "Não foi possível carregar os webhooks",
  "webhooks.errorBody": "Algo deu errado. Tente novamente.",
  "webhooks.proOnly":
    "Webhooks exigem o plano Pro ou superior. Os endpoints existentes continuam recebendo entregas.",
  "webhooks.create": "Adicionar webhook",
  "webhooks.createTitle": "Adicionar um webhook",
  "webhooks.createDescription":
    "O bex enviará um POST com um payload JSON assinado para esta URL sempre que um evento assinado ocorrer.",
  "webhooks.createEnabledHelp":
    "Começa a entregar imediatamente. Você pode ativá-lo depois em Configurações.",
  "webhooks.fieldName": "Nome",
  "webhooks.fieldNamePlaceholder": "ex.: deploy-alerts-slack-bot",
  "webhooks.fieldUrl": "URL do endpoint",
  "webhooks.fieldEvents": "Eventos a enviar",
  "webhooks.eventsLoading": "Carregando tipos de evento…",
  "webhooks.eventsLoadError":
    "Não foi possível carregar os tipos de evento. Tente novamente antes de salvar.",
  "webhooks.eventsRetry": "Tentar carregar os tipos de evento novamente",
  "webhooks.eventsEmpty":
    "Nenhum tipo de evento assinável está disponível no momento.",
  "webhooks.formUnavailableEvents":
    "A criação fica indisponível até que os tipos de evento sejam carregados.",
  "webhooks.formErrorsSummary":
    "Corrija os campos destacados e tente novamente.",
  "webhooks.validation.nameRequired": "Informe um nome para o webhook.",
  "webhooks.validation.nameDuplicate": "Já existe um webhook com este nome.",
  "webhooks.validation.urlRequired": "Informe a URL do endpoint.",
  "webhooks.validation.urlHTTPS":
    "Informe uma URL HTTPS absoluta sem credenciais embutidas.",
  "webhooks.validation.urlPublic":
    "Informe uma URL acessível pela internet pública. Endereços privados, de loopback e link-local não podem receber webhooks.",
  "webhooks.validation.eventsRequired": "Selecione pelo menos um evento.",
  "webhooks.validation.eventsInvalid":
    "A seleção de eventos mudou. Recarregue o catálogo e escolha novamente.",
  "webhooks.errors.planLimit":
    "Webhooks estão disponíveis no plano Pro e superiores. Este workspace está no Hobby, então não pode adicionar um endpoint.",
  "webhooks.planGate":
    "Webhooks estão disponíveis no plano Pro e superiores. Faça upgrade deste workspace para adicionar um endpoint.",
  "webhooks.errors.planFull":
    "Este espaço de trabalho atingiu o limite de webhooks do plano {plan} ({limit}). Exclua um endpoint para adicionar outro.",
  "webhooks.errors.endpointLimit":
    "Este workspace atingiu o limite de endpoints de webhook.",
  "webhooks.errors.endpointDisabled":
    "Ative este endpoint antes de reenviar uma entrega.",
  "webhooks.errors.deliveryPending":
    "Uma tentativa de entrega já está na fila. Aguarde a conclusão.",
  "webhooks.errors.staleState":
    "Este webhook foi alterado ou removido. Atualize e tente novamente.",
  "webhooks.manageRequired":
    "Você pode inspecionar este webhook, mas somente gerentes do workspace podem alterá-lo.",
  "webhooks.latestNever": "Nunca enviado",
  "webhooks.latestDelivered": "Bem-sucedida",
  "webhooks.latestFailed": "Falhou",
  "webhooks.latestRetrying": "Tentando novamente",
  "webhooks.createCancel": "Cancelar",
  "webhooks.createSubmit": "Criar webhook",
  "webhooks.createSuccess": "Webhook criado",
  "webhooks.createError": "Não foi possível criar o webhook",
  "webhooks.copy": "Copiar segredo de assinatura",
  "webhooks.copied": "Segredo copiado para a área de transferência",
  "webhooks.copyError":
    "Não foi possível copiar — selecione o texto e copie manualmente",
  "webhooks.toggle": "Ativado",
  "webhooks.enableSuccess": "{name} ativado",
  "webhooks.disableSuccess": "{name} desativado",
  "webhooks.toggleError": "Não foi possível atualizar {name}",
  "webhooks.delete": "Excluir",
  "webhooks.deleteConfirmTitle": "Excluir {name}?",
  "webhooks.deleteConfirmBody":
    "Nenhum outro evento será enviado a este endpoint, e o histórico de entregas dele será removido.",
  "webhooks.deleteCancel": "Cancelar",
  "webhooks.deleteSuccess": "{name} excluído",
  "webhooks.deleteError": "Não foi possível excluir {name}",
  "webhooks.history": "Histórico de entregas",
  "webhooks.historyTitle": "Entregas — {name}",
  "webhooks.historyBody":
    "Cada evento enviado a este endpoint, do mais recente ao mais antigo. As entregas com falha são repetidas com backoff exponencial; falhas repetidas desativam o endpoint.",
  "webhooks.historyEmptyTitle": "Ainda não há entregas",
  "webhooks.historyEmptyBody":
    "Dispare um evento assinado — um deploy, por exemplo — para vê-lo aqui.",
  "webhooks.historyFilteredEmptySuccessfulTitle":
    "Nenhuma entrega bem-sucedida",
  "webhooks.historyFilteredEmptyFailedTitle": "Nenhuma entrega com falha",
  "webhooks.historyFilteredEmptyRangeTitle": "Nenhuma entrega neste intervalo",
  "webhooks.historyFilteredEmptyBody":
    "Outras entregas podem corresponder a um status ou intervalo de tempo diferente.",
  "webhooks.historyClearFilters": "Limpar filtros",
  "webhooks.historyErrorTitle": "Não foi possível carregar as entregas",
  "webhooks.historyErrorBody": "Algo deu errado. Tente novamente.",
  "webhooks.colEvent": "Evento",
  "webhooks.colService": "Serviço",
  "webhooks.serviceDeleted": "(excluído)",
  "webhooks.colStatus": "Status",
  "webhooks.colAttempts": "Tentativa",
  "webhooks.colResponse": "Resposta",
  "webhooks.colWhen": "Quando",
  "webhooks.colActions": "Ações",
  "webhooks.status.pending": "Pendente",
  "webhooks.status.delivered": "Entregue",
  "webhooks.status.failed": "Falhou",
  "webhooks.httpStatus": "HTTP {status}",
  "webhooks.openSourceEvent": "{label} — abrir o evento de origem {id}",
  "webhooks.requestPayload": "Payload da requisição",
  "webhooks.endpointResponse": "Resposta do endpoint",
  "webhooks.noRequestEvidence": "Não há evidência da requisição disponível.",
  "webhooks.noResponseEvidence": "Nenhuma resposta foi registrada.",
  "webhooks.attemptIdentity":
    "Tentativa {attemptId} · evento de origem {eventId}",
  "webhooks.parentDeliveryStatus": "Estado da notificação: {status}",
  "webhooks.retryScheduled": "Próxima tentativa automática: {date}",
  "webhooks.resend": "Reenviar",
  "webhooks.resending": "Reenviando…",
  "webhooks.resendConfirmTitle": "Reenviar este webhook?",
  "webhooks.resendConfirmBody":
    "Isso enfileira uma nova tentativa assinada com o mesmo evento de origem e o mesmo payload da requisição.",
  "webhooks.resendCancel": "Cancelar",
  "webhooks.resendSuccess": "Reenvio do webhook enfileirado",
  "webhooks.resendError": "Não foi possível reenviar este webhook",
  "webhooks.loadMore": "Carregar mais",
  "webhooks.selectedCount_one": "{count} evento selecionado",
  "webhooks.selectedCount_many": "{count} de eventos selecionados",
  "webhooks.selectedCount_other": "{count} eventos selecionados",
  "webhooks.searchEvents": "Buscar eventos",
  "webhooks.searchNoMatches": "Nenhum evento corresponde à sua busca",
  "webhooks.allEvents": "Todos os eventos",
  "webhooks.groupToggle": "Alternar eventos de {group}",
  "webhooks.group.deploy": "Deploy",
  "webhooks.group.autoDeploy": "Deploy automático",
  "webhooks.group.serviceAvailability": "Disponibilidade do serviço",
  "webhooks.group.scaling": "Escalonamento",
  "webhooks.group.cronJobRun": "Execução de Cron Job",
  "webhooks.group.maintenance": "Manutenção",
  "webhooks.group.maintenanceMode": "Modo de manutenção",
  "webhooks.group.disk": "Disco",
  "webhooks.group.postgres": "Postgres",
  "webhooks.group.keyValue": "Key Value",
  "webhooks.group.suspension": "Suspensão",
  "webhooks.group.agentSession": "Agentes na nuvem",
  "webhooks.group.other": "Outros",
  "webhooks.event.deploy_started": "Deploy iniciado",
  "webhooks.event.branch_deleted": "Branch excluído",
  "webhooks.event.build_started": "Build iniciado",
  "webhooks.event.build_ended": "Build concluído",
  "webhooks.event.pre_deploy_started": "Pré-deploy iniciado",
  "webhooks.event.pre_deploy_ended": "Pré-deploy concluído",
  "webhooks.event.job_run_ended": "Execução de job concluída",
  "webhooks.event.auto_deploy_enabled": "Deploy automático ativado",
  "webhooks.event.auto_deploy_disabled": "Deploy automático desativado",
  "webhooks.event.deploy_ended": "Deploy concluído",
  "webhooks.event.zero_downtime_redeploy_started":
    "Reimplantação sem tempo de inatividade iniciada",
  "webhooks.event.zero_downtime_redeploy_ended":
    "Reimplantação sem tempo de inatividade concluída",
  "webhooks.event.image_pull_failed": "Falha ao baixar a imagem",
  "webhooks.event.artifact_fetch_failed": "Falha ao obter artefato",
  "webhooks.event.artifact_source_changed": "Origem de build alterada",
  "webhooks.event.pipeline_minutes_exhausted": "Minutos de pipeline esgotados",
  "webhooks.event.edge_cache_enabled": "Cache de borda ativado",
  "webhooks.event.edge_cache_disabled": "Cache de borda desativado",
  "webhooks.event.edge_cache_purged": "Cache de borda limpo",
  "webhooks.event.commit_ignored": "Commit ignorado",
  "webhooks.event.server_failed": "Falha no servidor",
  "webhooks.event.server_hardware_failure": "Falha de hardware do servidor",
  "webhooks.event.server_available": "Servidor disponível",
  "webhooks.event.autoscaling_started": "Escalonamento automático iniciado",
  "webhooks.event.autoscaling_ended": "Escalonamento automático concluído",
  "webhooks.event.branch_changed": "Branch alterado",
  "webhooks.event.cron_job_run_started": "Execução de Cron Job iniciada",
  "webhooks.event.cron_job_run_ended": "Execução de Cron Job concluída",
  "webhooks.event.maintenance_started": "Manutenção iniciada",
  "webhooks.event.maintenance_ended": "Manutenção concluída",
  "webhooks.event.maintenance_mode_enabled": "Modo de manutenção ativado",
  "webhooks.event.maintenance_mode_uri_updated":
    "URI do modo de manutenção atualizada",
  "webhooks.event.disk_created": "Disco criado",
  "webhooks.event.disk_updated": "Disco atualizado",
  "webhooks.event.disk_deleted": "Disco excluído",
  "webhooks.event.disk_snapshot_restored": "Snapshot do disco restaurado",
  "webhooks.event.postgres_created": "Postgres criado",
  "webhooks.event.postgres_restarted": "Postgres reiniciado",
  "webhooks.event.postgres_credentials_created":
    "Credenciais do Postgres criadas",
  "webhooks.event.postgres_credentials_deleted":
    "Credenciais do Postgres excluídas",
  "webhooks.event.postgres_backup_started": "Backup do Postgres iniciado",
  "webhooks.event.postgres_available": "Postgres disponível",
  "webhooks.event.postgres_unavailable": "Postgres indisponível",
  "webhooks.event.postgres_ha_status_changed":
    "Alta disponibilidade do Postgres alterada",
  "webhooks.event.postgres_cluster_leader_changed":
    "Líder do cluster Postgres alterado",
  "webhooks.event.workflow_version_ended":
    "Versão do fluxo de trabalho encerrada",
  "webhooks.event.postgres_connection_pool_changed":
    "Configuração do pool de conexões do Postgres alterada",
  "webhooks.event.postgres_connection_pool_enabled_changed":
    "Pool de conexões do Postgres alterado",
  "webhooks.event.postgres_disk_size_changed":
    "Tamanho do disco do Postgres alterado",
  "webhooks.event.postgres_disk_autoscaling_enabled_changed":
    "Escalonamento automático do disco do Postgres alterado",
  "webhooks.event.postgres_read_replicas_changed":
    "Réplicas de leitura do Postgres alteradas",
  "webhooks.event.postgres_read_replica_stale":
    "Réplica de leitura do Postgres desatualizada",
  "webhooks.event.postgres_backup_completed": "Backup do Postgres concluído",
  "webhooks.event.postgres_backup_failed": "Backup do Postgres falhou",
  "webhooks.event.postgres_pitr_checkpoint_started":
    "Checkpoint PITR do Postgres iniciado",
  "webhooks.event.postgres_pitr_checkpoint_completed":
    "Checkpoint PITR do Postgres concluído",
  "webhooks.event.postgres_pitr_checkpoint_failed":
    "Checkpoint PITR do Postgres falhou",
  "webhooks.event.postgres_wal_archive_failed":
    "Arquivamento de WAL do Postgres falhou",
  "webhooks.event.postgres_restore_succeeded":
    "Restauração do Postgres bem-sucedida",
  "webhooks.event.postgres_restore_failed": "Restauração do Postgres falhou",
  "webhooks.event.postgres_upgrade_started": "Atualização do Postgres iniciada",
  "webhooks.event.postgres_upgrade_succeeded":
    "Atualização do Postgres bem-sucedida",
  "webhooks.event.postgres_upgrade_failed": "Atualização do Postgres falhou",
  "webhooks.event.key_value_available": "Key Value disponível",
  "webhooks.event.key_value_unhealthy": "Key Value com problemas",
  "webhooks.event.key_value_config_restart":
    "Key Value reiniciado por mudança de configuração",
  "webhooks.event.service_suspended": "Serviço suspenso",
  "webhooks.event.service_resumed": "Serviço retomado",
  "webhooks.event.service_hibernated": "O serviço entrou em repouso",
  "webhooks.event.service_woken": "O serviço acordou",
  "webhooks.event.agent_session_turn_succeeded":
    "Turno da sessão do agente bem-sucedido",
  "webhooks.event.agent_session_turn_failed":
    "Turno da sessão do agente falhou",
  "webhooks.event.agent_session_needs_input":
    "Sessão do agente precisa de entrada",
  "webhooks.event.service_moved": "Serviço movido",
  "webhooks.event.server_restarted": "Servidor reiniciado",
  "webhooks.event.instance_count_changed": "Número de instâncias alterado",
  "webhooks.event.autoscaling_config_changed":
    "Configuração de escalonamento automático alterada",
  "webhooks.event.plan_changed": "Plano alterado",
  "webhooks.newTitle": "Criar um novo webhook",
  "webhooks.newMenuLabel": "Novo webhook",
  "webhooks.backToList": "Voltar para webhooks",
  "webhooks.fieldNameHelp": "Um nome único para este webhook.",
  "webhooks.fieldUrlHelp":
    "O bex envia cada notificação para esta URL como uma requisição POST.",
  "webhooks.fieldUrlPlaceholder": "https://example.com/webhooks/bex",
  "webhooks.fieldEventsHelp":
    "Escolha quais eventos do seu workspace dispararão uma notificação de webhook.",
  "webhooks.detailKicker": "Webhook",
  "webhooks.idLabel": "ID do webhook:",
  "webhooks.copyId": "Copiar ID do webhook",
  "webhooks.copyUrl": "Copiar URL do endpoint",
  "webhooks.copiedGeneric": "Copiado para a área de transferência",
  "webhooks.showMore": "Mostrar mais {count}",
  "webhooks.showLess": "Mostrar menos",
  "webhooks.createdByOn": "Criado por {creator} em {date}",
  "webhooks.createdOn": "Criado em {date}",
  "webhooks.tabActivity": "Atividade",
  "webhooks.tabSettings": "Configurações",
  "webhooks.recentDeliveries": "Entregas recentes",
  "webhooks.recentDeliveriesHint":
    "Cada linha é uma tentativa de entrega. Novas tentativas aparecem automaticamente enquanto esta aba estiver visível.",
  "webhooks.refresh": "Atualizar",
  "webhooks.filterAll": "Todas",
  "webhooks.filterSuccessful": "Bem-sucedidas",
  "webhooks.filterFailed": "Com falha",
  "webhooks.sentAfter": "Enviado depois de",
  "webhooks.sentBefore": "Enviado antes de",
  "webhooks.destinationBlocked": "Destino não permitido",
  "webhooks.destinationUnreachableNotice":
    "Este endereço não é acessível pela internet, então toda entrega para ele falhará. Use um endereço HTTPS público.",
  "webhooks.transportError": "Erro de transporte",
  "webhooks.enabledBadge": "Ativado",
  "webhooks.disabledBadge": "Desativado",
  "webhooks.view": "Ver webhook",
  "webhooks.settingsGeneral": "Geral",
  "webhooks.disabledReasonAuto":
    "Desativado automaticamente após falhas de entrega repetidas.",
  "webhooks.settingsStatus": "Status",
  "webhooks.settingsStatusHelp":
    "Webhooks não enviam nenhuma notificação enquanto estiverem desativados.",
  "webhooks.settingsEvents": "Eventos assinados",
  "webhooks.saveChanges": "Salvar alterações",
  "webhooks.updateSuccess": "Webhook atualizado",
  "webhooks.updateError": "Não foi possível atualizar o webhook",
  "webhooks.secretLabel": "Segredo de assinatura",
  "webhooks.secretHelp":
    "Um token usado para assinar e verificar os payloads das requisições. Somente administradores do workspace podem vê-lo.",
  "webhooks.secretShow": "Mostrar segredo",
  "webhooks.secretHide": "Ocultar segredo",
  "webhooks.secretLoadError":
    "Não foi possível carregar o segredo de assinatura.",
  "webhooks.deleteSection": "Excluir webhook",
  "webhooks.deleteTypeToConfirm": "Digite {command} abaixo para confirmar.",
  "webhooks.deleteCommandLabel": "Confirmação",
};

export default ptWebhooks;
