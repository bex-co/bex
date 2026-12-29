export const pt = {
  freshness: {
    notLoaded: "Aguardando a primeira atualização",
    current: "Atual",
    stale: "Desatualizado",
  },
  access: {
    offline: "Reconecte-se para verificar o acesso antes de continuar.",
    checking: "Verificando acesso…",
    unavailable: "Não foi possível verificar o seu acesso. Tente novamente.",
    changed: "Seu acesso neste workspace mudou.",
    cannotOpen: "Este item não está disponível com o seu acesso atual.",
    restrictedTitle: "Restrito",
    backToStatus: "Voltar para Status",
  },
  navigation: {
    status: "Status",
    activity: "Atividade",
    sessions: "Sessões",
    notifications: "Alertas",
  },
  notifications: {
    inboxChecking: "Verificando acesso e atualizando alertas…",
    inboxError:
      "Não foi possível atualizar os alertas. Verifique sua conexão e tente novamente.",
    benefit:
      "Receba no celular atualizações importantes sobre serviços e deploys.",
    emptyTitle: "Ainda não há alertas",
    title: "Alertas",
    body: "Alertas operacionais recentes deste workspace.",
    settings: "Notificações push",
    permissionExplanation:
      "O bex só pede permissão de notificação quando você toca em Ativar. Você pode alterar a permissão depois nas configurações do sistema.",
    enable: "Ativar",
    disable: "Desativar",
    recent: "Recentes (%{count})",
    markAllRead: "Marcar tudo como lido",
    empty: "As atualizações de serviços e deploys aparecem aqui.",
    unread: "não lido",
    states: {
      checking: "Verificando permissão…",
      unconfigured: "O push não está configurado para este build.",
      unavailable: "A entrega de push está desativada neste servidor bex.",
      disabled: "Desativado",
      denied: "Permissão negada",
      revoked: "A permissão foi revogada nas configurações do sistema",
      enabling: "Ativando…",
      enabled: "Ativado",
      offline: "Offline — o registro será corrigido após a reconexão",
      error: "Não foi possível concluir o registro",
    },
  },
  status: {
    overview: "Saúde dos recursos",
    healthy: "Saudável",
    review: "Revisar",
    unknown: "Desconhecido",
    title: "Status",
    body: "Confira seus serviços e veja o que precisa de atenção.",
  },
  usageGlance: {
    title: "Uso do mês até agora",
    states: {
      complete: "Dados completos",
      partial: "Dados parciais",
      unknown: "Cobertura não confirmada",
      unavailable: "Indisponível",
      "healthy-empty": "Completo · sem uso",
    },
    meters: {
      instance_seconds: "Computação",
      cron_instance_seconds: "Computação do Cron Job",
      cron_minimum_microusd: "Mínimo do Cron Job",
      egress_bytes: "Largura de banda",
      build_seconds: "Minutos de build",
      storage_gb_seconds: "Armazenamento de datastore usado",
      storage_capacity_gb_seconds: "Armazenamento de datastore",
      disk_gb_seconds: "Disco",
      custom_domain_seconds: "Domínios personalizados além do plano",
      object_storage_gb_seconds: "Armazenamento de objetos",
      object_storage_ingress_bytes:
        "Largura de banda de entrada do armazenamento de objetos",
      object_storage_egress_bytes:
        "Largura de banda de saída do armazenamento de objetos",
      sandbox_compute_seconds: "Computação de sandbox",
      sandbox_cpu_seconds: "CPU de sandbox",
      sandbox_memory_gb_seconds: "Memória de sandbox",
      sandbox_snapshot_gb_seconds: "Armazenamento de snapshots de sandbox",
      agent_model_cost_microusd: "Uso de modelo",
      agent_model_input_tokens: "Tokens de entrada",
      agent_model_output_tokens: "Tokens de saída",
      agent_model_cache_read_tokens: "Tokens de leitura de cache",
      agent_model_cache_write_tokens: "Tokens de gravação de cache",
    },
    otherMeter: "Outro uso",
    sources: {
      instance: "Computação",
      build: "Minutos de build",
      storage: "Armazenamento de datastore",
      disk: "Disco",
      sandbox: "Sandboxes",
      http: "Respostas HTTP",
      websocket: "Respostas WebSocket",
      direct: "Iniciado pelo serviço",
      postgres: "Largura de banda do Postgres",
      key_value: "Largura de banda do Key Value",
      other: "Outras fontes",
    },
    units: {
      hours: "%{value} h",
      minutes: "%{value} min",
      gbHours: "%{value} GB-h",
      cpuHours: "%{value} CPU-h",
      vcpuHours: "%{value} vCPU-h",
      bytes: "%{value} B",
      kilobytes: "%{value} KB",
      megabytes: "%{value} MB",
      gigabytes: "%{value} GB",
      terabytes: "%{value} TB",
    },
    empty: "Os dados completos não indicam nenhum uso diferente de zero.",
    noEvidence: "Os totais de uso ainda não estão disponíveis.",
    through: "Medido até %{time}",
    degraded: "Algumas fontes de uso estão atrasadas: %{sources}",
    refreshUnavailable:
      "A atualização está indisponível. Exibindo os últimos totais recebidos.",
    loading: "Carregando o uso do mês até agora…",
  },
  activity: {
    explore: "Explorar a atividade do serviço",
    title: "Atividade",
    body: "Escolha um serviço para inspecionar deploys, eventos, métricas e logs ao vivo somente leitura.",
    timelineTitle: "Deploys e eventos",
    deploy: "Deploy",
    rollbackTo: "Rollback para %{deploy}",
    empty: "Ainda não há deploys nem eventos.",
    loadMore: "Carregar atividade anterior",
  },
  resources: {
    search: "Buscar recursos",
    clearSearch: "Limpar busca",
    resetFilters: "Limpar filtros",
    noMatches: "Nenhum recurso correspondente",
    service: "Serviço",
    unknownStatus: "desconhecido",
    updatedAt: "Atualizado %{time}",
    waitingForUpdate: "Aguardando a primeira atualização",
    filterLabel: "Filtrar recursos por tipo",
    filters: {
      all: "Todos",
      service: "Serviços",
      database: "Postgres",
      keyValue: "Key Value",
    },
    partialError:
      "Alguns dados de recursos não puderam ser atualizados. Os dados exibidos podem estar desatualizados.",
    loadError:
      "Não foi possível carregar os recursos. Puxe para baixo para tentar novamente.",
    loading: "Carregando a saúde dos recursos…",
    emptyTitle: "Nenhum recurso",
    emptyBody: "Este workspace ainda não tem recursos supervisionados.",
    emptyFilter: "Nenhum recurso corresponde a este filtro.",
    ungrouped: "Recursos do workspace",
    resourceAccessibility: "%{name}, %{type}, status %{status}",
  },
  service: {
    title: "Serviço",
    overview: "Estado atual",
    region: "Região",
    replicas: "Instâncias",
    instancesSuspended: "0 (%{n} ao retomar)",
    instancesSleeping: "0 (%{n} ao despertar)",
    revision: "Revisão",
    latestDeploy: "Último deploy",
    partialError:
      "Algumas evidências do serviço não puderam ser atualizadas. Os dados exibidos podem estar desatualizados.",
    loadError: "Não foi possível carregar as evidências do serviço.",
    notFoundTitle: "Serviço não encontrado",
    notFoundBody:
      "Este serviço não existe neste workspace ou você não tem acesso a ele.",
  },
  cron: {
    title: "Histórico de execuções do cron",
    description:
      "Execuções recentes e tempos informados pelo servidor. Executar agora substitui qualquer execução atualmente ativa.",
    runNow: "Executar agora",
    endsRun: "A execução em andamento, %{run}, será cancelada.",
    cancelCurrent: "Cancelar execução atual",
    suspended:
      "Executar agora está indisponível enquanto este serviço estiver suspenso. Uma execução já ativa ainda pode ser cancelada.",
    refreshRequired:
      "A ação anterior pode ter sido efetivada. Atualize o histórico com sucesso antes de confirmar outra ação.",
    refresh: "Atualizar histórico de execuções",
    refreshing: "Atualizando…",
    loadError: "Não foi possível carregar o histórico de execuções do cron.",
    refreshError:
      "Não foi possível atualizar. Exibindo as execuções carregadas anteriormente.",
    empty: "Ainda não há execuções do cron.",
    loadMore: "Carregar execuções anteriores",
    started: "Início: %{time}",
    finished: "Fim: %{time}",
    duration: "Duração: %{duration}",
    notStarted: "não informado",
    status: {
      inProgress: "Em andamento",
      succeeded: "Bem-sucedida",
      failed: "Falhou",
      canceled: "Cancelada",
      unknown: "Desconhecido",
    },
    feedback: {
      ambiguous:
        "A resposta terminou sem um resultado confirmado. Atualize o histórico de execuções antes de revisar e confirmar outra ação.",
      convergenceTimeout:
        "O servidor aceitou a ação, mas o histórico de execuções não convergiu antes de o polling terminar. Atualize o histórico antes de outra ação.",
    },
  },
  // The server's own words; tokenLabel falls back to a readable token.
  vocabulary: {
    status: {
      running: "Em execução",
      available: "Disponível",
      live: "No ar",
      succeeded: "Bem-sucedido",
      successful: "Bem-sucedido",
      failed: "Falhou",
      unavailable: "Indisponível",
      error: "Erro",
      recovery_failed: "Falha na recuperação",
      build_failed: "Falha no build",
      pre_deploy_failed: "Falha no pré-deploy",
      update_failed: "Falha no deploy",
      unsuccessful: "Falhou",
      creating: "Criando",
      pending: "Pendente",
      building: "Em build",
      deploying: "Em deploy",
      deleting: "Excluindo",
      recovery_in_progress: "Recuperação em andamento",
      config_restart: "Reiniciando",
      upgrading: "Atualizando",
      suspended: "Suspenso",
      created: "Criado",
      queued: "Na fila",
      build_in_progress: "Build em andamento",
      pre_deploy_in_progress: "Pré-deploy em andamento",
      update_in_progress: "Deploy em andamento",
      canceled: "Cancelado",
      deactivated: "Desativado",
      hibernated: "Em repouso",
    },
    serviceType: {
      web_service: "Serviço web",
      private_service: "Serviço privado",
      background_worker: "Worker em segundo plano",
      cron_job: "Tarefa cron",
      static_site: "Site estático",
      build_source: "Origem de build",
    },
    prState: {
      open: "Aberto",
      merged: "Mesclado",
      closed: "Fechado",
    },
  },
  metrics: {
    cores: "%{value} núcleos",
    title: "Snapshot de métricas",
    window: "Última hora · atualiza a cada 30 segundos",
    cpu: "CPU",
    memory: "Memória",
    network: "Rede de saída",
    loading: "Carregando %{metric}",
    unavailable: "A fonte de métricas não está configurada.",
    error: "Não foi possível carregar esta métrica.",
    refreshError:
      "Não foi possível atualizar. Exibindo os últimos valores carregados.",
    partial: "Amostras parciais — os últimos valores válidos são exibidos.",
    degraded: "Pode estar subestimado: %{sources}",
    noData: "Nenhuma amostra nesta janela.",
    lastSample: "Última amostra: %{time}",
    accessibilitySummary:
      "%{metric}, atual %{value}, %{points} amostras na última hora",
  },
  events: {
    unknown: "Evento: %{type}",
    noType: "tipo desconhecido",
    branchTransition: "Branch %{from} → %{to}",
    countTransition: "Instâncias %{from} → %{to}",
    reason: "Motivo: %{reason}",
    reasons: {
      superseded: "Um deploy mais recente substituiu este deploy.",
      image_pull_backoff:
        "O runtime não conseguiu baixar a imagem configurada.",
      readiness_failed: "Uma instância em execução falhou no health check.",
      root_directory:
        "Nenhum arquivo alterado correspondeu ao diretório raiz do serviço.",
      build_filter:
        "Os arquivos alterados não passaram pelos filtros de build do serviço.",
      skip_phrase: "A mensagem do commit pediu que este deploy fosse ignorado.",
      non_zero_exit: "A execução terminou com o status %{exitCode}.",
      oom_killed: "A execução ficou sem memória e foi interrompida.",
      early_exit:
        "O processo da instância terminou e foi reiniciado. Espera-se que um serviço continue em execução.",
      disk_restore_failed:
        "A restauração do disco a partir de um snapshot falhou, por isso o serviço está parado.",
      health_check_restart:
        "A instância falhou repetidamente no health check e foi reiniciada.",
      evicted: "A execução foi removida do nó antes de terminar.",
      timed_out: "A execução atingiu o limite de 12 horas e foi interrompida.",
      retries_exhausted: "Falhou em todas as tentativas.",
      instance: {
        non_zero_exit:
          "O processo da instância terminou com o status %{exitCode} e foi reiniciado.",
        oom_killed:
          "A instância ficou sem memória (limite de %{memory}) e foi reiniciada.",
        readiness_failed_result:
          "Uma instância em execução falhou no health check: %{result}.",
        oom_killed_no_limit: "A instância ficou sem memória e foi reiniciada.",
        evicted: "A instância foi removida e substituída.",
        evicted_reason: "A instância foi removida e substituída. %{result}",
        health_check_restart_result:
          "A instância falhou repetidamente no health check e foi reiniciada. Último resultado: %{result}.",
        health_check_restart_137:
          "Código de saída 137 (SIGKILL): a instância não foi encerrada corretamente quando foi reiniciada por falhas repetidas no health check.",
        health_check_restart_exit:
          "Seu processo terminou com o status %{exitCode} ao ser reiniciado.",
      },
      build: {
        oom_killed: "O build ficou sem memória (limite de %{memory}).",
        oom_killed_no_limit: "O build ficou sem memória.",
      },
      job: {
        non_zero_exit: "O job terminou com o status %{exitCode}.",
        oom_killed:
          "O job ficou sem memória (limite de %{memory}) e foi interrompido.",
        oom_killed_no_limit: "O job ficou sem memória e foi interrompido.",
        evicted: "O job foi removido do nó antes de terminar.",
        evicted_reason: "O job foi removido do nó antes de terminar. %{result}",
        timed_out: "O job atingiu o limite de 30 dias e foi interrompido.",
      },
    },
    types: {
      deploy_started: "Deploy iniciado",
      deploy_ended: "Deploy concluído",
      zero_downtime_redeploy_started:
        "Reimplantação sem tempo de inatividade iniciada",
      zero_downtime_redeploy_ended:
        "Reimplantação sem tempo de inatividade concluída",
      build_started: "Build iniciado",
      build_ended: "Build concluído",
      pre_deploy_started: "Pré-deploy iniciado",
      pre_deploy_ended: "Pré-deploy concluído",
      initial_deploy_hook_started: "Hook de deploy inicial iniciado",
      initial_deploy_hook_ended: "Hook de deploy inicial concluído",
      image_pull_failed: "Falha ao baixar a imagem",
      artifact_fetch_failed: "Falha ao obter artefato",
      pipeline_minutes_exhausted: "Minutos de pipeline esgotados",
      cron_job_run_started: "Execução do cron iniciada",
      cron_job_run_ended: "Execução do cron concluída",
      job_started: "Job iniciado",
      job_run_ended: "Job concluído",
      job_canceled: "Job cancelado",
      suspender_removed: "Retomado",
      suspender_added: "Suspenso",
      server_failed: "Falha na instância",
      server_hardware_failure: "Falha de hardware",
      server_restarted: "Servidor reiniciado",
      service_resumed: "Serviço retomado",
      service_suspended: "Serviço suspenso",
      service_hibernated: "O serviço entrou em repouso",
      service_woken: "O serviço acordou",
      server_available: "Serviço recuperado",
      service_disk_usage_high: "Uso de disco alto",
      service_disk_usage_recovered: "Uso de disco normalizado",
      autoscaling_started: "Escalonamento automático iniciado",
      autoscaling_ended: "Escalonamento automático concluído",
      autoscaling_config_changed:
        "Configuração de escalonamento automático alterada",
      instance_count_changed: "Número de instâncias alterado",
      branch_changed: "Branch alterado",
      branch_deleted: "Branch excluído",
      commit_ignored: "Commit ignorado",
      plan_changed: "Tipo de instância alterado",
      maintenance_mode_enabled: "Configuração do modo de manutenção alterada",
      maintenance_mode_uri_updated: "URI do modo de manutenção atualizada",
      edge_cache_enabled: "Cache de borda ativado",
      edge_cache_disabled: "Cache de borda desativado",
      edge_cache_purged: "Cache de borda limpo",
      env_vars_changed: "Variáveis de ambiente alteradas",
      service_environment_changed: "Configuração do ambiente alterada",
      service_moved: "Serviço movido",
      env_group_linked: "Grupo de ambiente vinculado",
      env_group_unlinked: "Grupo de ambiente desvinculado",
      auto_deploy_enabled: "Deploy automático atualizado",
      auto_deploy_disabled: "Deploy automático atualizado",
      auto_deploy_changed: "Deploy automático atualizado",
      idle_timeout_changed: "Timeout de inatividade atualizado",
      root_directory_changed: "Configurações de build e deploy alteradas",
      dockerfile_path_changed: "Configurações de build e deploy alteradas",
      docker_context_changed: "Configurações de build e deploy alteradas",
      port_changed: "Porta alterada",
      build_filter_changed: "Configurações de build e deploy alteradas",
      commands_changed: "Configurações de build e deploy alteradas",
      source_changed: "Configurações de build e deploy alteradas",
      artifact_source_changed: "Origem de build alterada",
      display_name_changed: "Nome de exibição alterado",
      pre_deploy_command_changed: "Configurações de build e deploy alteradas",
      max_shutdown_delay_changed: "Configurações de build e deploy alteradas",
      publish_path_changed: "Configurações do site estático alteradas",
      routes_changed: "Configurações do site estático alteradas",
      headers_changed: "Configurações do site estático alteradas",
      custom_domain_added: "Domínio personalizado adicionado",
      custom_domain_removed: "Domínio personalizado removido",
      custom_domain_verified: "Domínio personalizado verificado",
      disk_created: "Disco criado",
      disk_updated: "Disco atualizado",
      disk_deleted: "Disco excluído",
      disk_snapshot_restored: "Snapshot do disco restaurado",
      deploy_hook_regenerated: "Configurações de build e deploy alteradas",
      notify_on_fail_changed: "Notificações de falha atualizadas",
      subdomain_policy_changed: "Subdomínio da plataforma atualizado",
      ip_allow_list_changed: "Configurações do serviço alteradas",
    },
  },
  datastores: {
    overview: "Estado atual",
    postgres: "Postgres",
    keyValue: "Key Value",
    plan: "Plano",
    region: "Região",
    id: "ID do recurso",
    loadError:
      "Este datastore não pôde ser atualizado. O estado exibido pode estar desatualizado; puxe para baixo para tentar novamente.",
    notFoundTitle: "Datastore não encontrado",
    notFoundBody:
      "Este datastore não existe neste workspace ou você não tem acesso a ele.",
  },
  postgresInsights: {
    title: "Insights do Postgres",
    connection: "Alcançabilidade do banco de dados",
    capacity: "Capacidade",
    logicalSize: "Tamanho lógico do banco de dados",
    diskUsed: "Disco usado",
    diskCapacity: "Capacidade do disco",
    connections: "Conexões",
    tables: "Sinais de varredura de tabelas",
    tableSummary: "%{size} · seq %{sequential} · idx %{index} · dead %{dead}",
    noTableData: "Nenhuma observação de tabela foi retornada.",
    sourceUnavailable: "Esta fonte de insights não está configurada.",
    transportError:
      "Esta requisição de insights não conseguiu alcançar o servidor.",
    blocked: {
      suspended: "Retome o banco de dados para ver seus insights.",
      starting:
        "Os insights aparecem quando o banco de dados estiver disponível.",
    },
    state: {
      loading: "Verificando",
      empty: "Sem observações",
      current: "Atual",
      stale: "Desatualizado",
      degraded: "Parcial",
      suspended: "Suspenso",
      starting: "Ainda não está pronto",
      "source-unavailable": "Fonte indisponível",
      "transport-error": "Erro de conexão",
    },
    connectionState: {
      loading: "Verificando a resposta do banco de dados…",
      empty: "Sem observações do banco de dados",
      current: "O banco de dados respondeu",
      stale: "A última resposta está desatualizada",
      degraded: "Somente parte da verificação foi concluída",
      suspended: "O banco de dados está suspenso",
      starting: "O banco de dados ainda não está pronto",
      "source-unavailable": "Fonte de insights do banco de dados indisponível",
      "transport-error":
        "A verificação do banco de dados não conseguiu alcançar o servidor",
    },
  },
  keyValueInsights: {
    title: "Insights do Key Value",
    refreshing: "Atualizando os insights do Key Value",
    window: "Última hora · atualiza a cada 30 segundos",
    connectionHealth: "Disponibilidade (não é um ping de protocolo)",
    storage: "Armazenamento usado / capacidade",
    noDisk: "Instâncias gratuitas de Key Value não persistem dados em disco",
    memory: "Memória usada",
    connections: "Clientes conectados",
    accessibilitySummary:
      "%{metric}: %{value}, com base em %{points} observações",
    health: {
      available: "Disponível",
      creating: "Criando",
      restarting: "Reiniciando",
      unavailable: "Indisponível",
      suspended: "Suspenso",
      unknown: "Desconhecido",
    },
  },
  safeActions: {
    cardTitle: "Ações seguras",
    title: "Confirmar ação",
    message:
      "Confirme esta ação e este alvo exatos. O app não repetirá uma mutação automaticamente.",
    serverConfirmation:
      "Este recurso protegido exige uma segunda confirmação. Frase do servidor: %{confirmation}",
    autoDeployOff:
      "O deploy automático será desativado neste serviço para evitar deploys acidentais.",
    confirm: "Confirmar",
    cancel: "Cancelar",
    pending: "Enviando…",
    accepted: "O servidor aceitou a ação. Aguardando o novo estado…",
    noneAvailable: "Nenhuma ação segura está disponível no estado atual.",
    dismiss: "Dispensar",
    refreshFirst: "Atualize primeiro",
    actions: {
      triggerDeploy: "Fazer deploy do mais recente",
      cancelDeploy: "Cancelar deploy ativo",
      rollbackDeploy: "Fazer rollback do deploy",
      restartService: "Reiniciar serviço",
      suspendService: "Suspender serviço",
      resumeService: "Retomar serviço",
      restartDatabase: "Reiniciar Postgres",
      suspendDatabase: "Suspender Postgres",
      resumeDatabase: "Retomar Postgres",
      suspendKeyValue: "Suspender Key Value",
      resumeKeyValue: "Retomar Key Value",
    },
    feedback: {
      success:
        "O servidor aceitou a ação. O estado atualizado continuará sendo atualizado a partir do servidor.",
      acceptedUnverified:
        "O servidor aceitou a ação, mas esta API não consegue comprovar que a ação foi concluída. Continue verificando o estado atual.",
      authorizationDenied:
        "Você não tem autorização para executar esta ação. Nenhum sucesso foi presumido.",
      conflict:
        "O estado do recurso mudou, então a ação não foi enviada. Atualize e revise novamente.",
      timeoutUnknown:
        "A resposta expirou e a ação pode ter sido efetivada. Atualize o estado do servidor antes de criar outra confirmação.",
      auditPending:
        "A ação foi efetivada, mas o resultado da auditoria ainda está pendente.",
      auditUnavailable:
        "O resultado da ação está incompleto porque o estado da auditoria está indisponível.",
      failed:
        "A ação falhou. O estado atual do servidor não foi alterado localmente.",
      canceled: "A ação pendente foi cancelada localmente.",
    },
  },
  resourceActions: {
    blocked: {
      protectedConfirmation:
        "Este recurso protegido precisa de uma confirmação extra antes que esta ação possa ser executada.",
      suspended:
        "Indisponível enquanto o recurso estiver suspenso. Retome-o primeiro.",
      alreadySuspended:
        "Este recurso já está suspenso, então não há nada para suspender.",
      noActiveDeploy: "Não há nenhum deploy ativo para cancelar agora.",
      noActiveRun: "Não há nenhuma execução ativa para cancelar agora.",
      noEligibleRollbackTarget:
        "Nenhum deploy anterior é elegível como alvo de rollback.",
      billingBlocked:
        "O faturamento precisa de atenção antes que esta ação possa ser executada. Resolva no painel.",
      notSuspended:
        "Este recurso não está suspenso, então não há nada para retomar.",
      expired:
        "O plano gratuito expirou, por isso este recurso permanece suspenso. Mude para um plano pago para retomá-lo.",
      recoveryFailed:
        "A recuperação deste banco de dados falhou, por isso ele permanece neste estado até ser excluído. Exclua-o e inicie uma nova recuperação.",
      freeHoursExhausted:
        "Este workspace usou suas horas de instância gratuitas do mês, por isso este serviço permanece suspenso. Serviços gratuitos são retomados no próximo mês, ou mude para um plano pago para executá-lo agora.",
      bandwidthExhausted:
        "Este workspace usou a largura de banda incluída do mês, por isso este serviço permanece suspenso. Os serviços são retomados no próximo mês, ou adicione um método de pagamento para executá-los agora.",
      highEgress:
        "Este serviço web gratuito enviou um volume anormalmente alto de tráfego para a internet pública, por isso permanece suspenso. Faça upgrade do plano de computação para executá-lo.",
      paidPlanRequired:
        "O acesso ao shell exige um plano de computação pago. Serviços gratuitos não têm SSH nem shell.",
      scalePlanRequired:
        "As regras de IP de entrada para serviços web e sites estáticos exigem o plano Scale ou superior.",
      noRunningInstance:
        "Este serviço ainda não tem nenhum deploy no ar. Faça um deploy primeiro ou aguarde até que um deploy em andamento entre no ar.",
      noSuccessfulBuild:
        "Nenhum build bem-sucedido foi detectado ainda. Aguarde a publicação do primeiro deploy.",
      buildSourceNotBuilt:
        "A fonte de build deste serviço ainda não foi compilada. Faça o build dela primeiro.",
      diskAttached: "Este serviço já tem um disco. Um serviço só pode ter um.",
      multipleInstances:
        "Serviços com disco persistente podem executar apenas uma instância. Reduza para 1 instância antes de adicionar um disco.",
      autoscalingEnabled:
        "Serviços com disco persistente não podem usar escalonamento automático. Desative o escalonamento automático antes de adicionar um disco.",
      diskRestoreInProgress:
        "Um snapshot já está sendo restaurado neste disco. Aguarde o fim dessa restauração.",
      unavailable:
        "O servidor não conseguiu confirmar esta ação agora. Tente novamente.",
      generic:
        "O servidor não está permitindo esta ação agora. Tente novamente.",
    },
  },
  sessions: {
    title: "Sessões de agente",
    body: "Atribua e supervisione o trabalho de agentes de código pelo celular.",
    gated: "Requer a fase 1 da ADR047",
  },
  agentSessions: {
    heading: "Seus agentes, num relance",
    description:
      "Acompanhe o progresso, revise resultados ou inicie uma nova tarefa.",
    newShort: "Nova",
    loading: "Carregando sessões…",
    refreshError:
      "Não foi possível atualizar. Exibindo as sessões carregadas anteriormente.",
    unavailable: "Não foi possível carregar as sessões. Tente novamente.",
    loadMore: "Carregar mais",
    emptyTitle: "Ainda não há sessões de agente",
    emptyBody:
      "Atribua uma tarefa de agente de código a um repositório pelo celular.",
    phase: {
      creating: "Iniciando",
      running: "Em execução",
      resuming: "Retomando",
      redispatching: "Reenviando",
      completed: "Concluída",
      failed: "Falhou",
      canceling: "Cancelando",
      canceled: "Cancelada",
      unknown: "Desconhecida",
    },
    composer: {
      new: "Nova sessão",
      title: "Nova sessão de agente",
      close: "Fechar",
      repo: "Repositório",
      agent: "Agente",
      agentAuto: "Automático",
      model: "Modelo",
      modelDefault: "%{model} (padrão)",
      sandbox: "Sandbox",
      sandboxOption: "%{name} · %{cpu} CPU, %{memory} GB de memória",
      sandboxDefault: "%{template} (padrão)",
      pickerDone: "Concluído",
      pickerCancel: "Cancelar",
      searchRepo: "Buscar repositórios",
      searchEmpty: "Nenhum repositório corresponde",
      prompt: "Tarefa",
      promptPlaceholder: "Pergunte qualquer coisa",
      submit: "Atribuir tarefa",
      submitted: "Sessão atribuída.",
      openSession: "Abrir sessão",
      reposError: "Não foi possível carregar os repositórios.",
      noRepos:
        "Ainda não há repositórios. Dê ao GitHub App do bex acesso a um repositório no desktop.",
      refreshError:
        "Não foi possível atualizar. Exibindo as opções carregadas anteriormente.",
      setupError:
        "Não foi possível carregar a configuração. Verifique sua conexão e tente novamente.",
      setupTitle: "Conclua a configuração no desktop",
      needGithub: "Conecte o GitHub no desktop para abrir pull requests.",
      needModelKey:
        "Um administrador do workspace precisa adicionar uma chave de provedor de modelo em Configurações → Agentes do workspace, no painel web, para executar sessões.",
      notEnabledTitle: "As sessões de agente não estão configuradas",
      notEnabled:
        "Esta plataforma não ativou as sessões de agente na nuvem. Peça ao seu operador para configurar o gateway de sessões de agente.",
      connectGithub: "Conectar GitHub",
    },
    detail: {
      title: "Sessão",
      overview: "Visão geral",
      phase: "Fase",
      updated: "Atualizado %{time}",
      unavailable: "Esta sessão está indisponível.",
      notFoundTitle: "Sessão não encontrada",
      notFoundBody:
        "Esta sessão não existe neste workspace ou você não tem acesso a ela.",
      failure: "Falha",
      deliveryNote: "Alterações não totalmente entregues",
      pullRequest: "Pull request",
      draftPr: "Pull request em rascunho",
      openPr: "Abrir no GitHub",
      cancel: "Cancelar sessão",
      refreshError:
        "Não foi possível atualizar. Exibindo os detalhes da sessão carregados anteriormente.",
      stale:
        "Os detalhes da sessão podem estar desatualizados. Puxe para baixo para atualizar.",
    },
  },
  auth: {
    loadingTitle: "Abrindo o bex",
    loadingBody: "Restaurando sua sessão segura.",
    signInTitle: "Entrar no bex",
    signInBody:
      "Continue no navegador do sistema. O app nunca vê sua senha nem a resposta do MFA.",
    signInAction: "Continuar com segurança",
    signInError:
      "O login não foi concluído. Verifique sua conexão e tente novamente.",
    callbackTitle: "Concluindo o login",
    callbackBody: "Protegendo sua sessão e abrindo o bex.",
    expiredTitle: "A sessão precisa de uma conexão",
    expiredBody:
      "Seu token de acesso expirou enquanto o bex estava offline. Reconecte-se para atualizá-lo com segurança.",
    retry: "Tentar novamente",
    signOutUnconfirmed:
      "Você saiu neste dispositivo, mas o bex não conseguiu avisar o servidor. Ele tentará de novo quando você se reconectar. Se fechar o app antes disso, revogue o bex mobile em Configurações → Agentes conectados, em dashboard.bex.co.",
    signOut: "Sair",
  },
  invite: {
    title: "Convite para o workspace",
    organizationTitle: "Convite para a organização",
    received: {
      title: "Convites para você",
      from: "%{inviter} convidou você para %{name}",
      to: "Você foi convidado a entrar em %{name}",
      open: "Ir para o workspace",
    },
    loading: "Protegendo este convite no seu dispositivo.",
    signInBody:
      "Entre no navegador do sistema com o endereço de e-mail que recebeu este convite e depois volte aqui para revisá-lo.",
    signIn: "Entrar para revisar",
    notNow: "Agora não",
    signInError:
      "O login não foi concluído. O convite continua protegido neste dispositivo para que você possa tentar novamente.",
    reading: "Carregando este convite.",
    readyBody:
      "Aceitar concede à sua conta atual do bex o acesso descrito por este link de uso único. Somente o endereço de e-mail que recebeu o convite pode aceitá-lo.",
    accept: "Aceitar convite",
    accepting: "Aceitando este convite uma única vez. Mantenha o app aberto.",
    retryTitle: "Convite não confirmado",
    retry: "Tentar aceitar novamente",
    retryable: {
      transport:
        "A resposta terminou antes que o bex pudesse confirmar o resultado. O convite continua protegido; tente novamente explicitamente quando estiver conectado.",
      unavailable:
        "O bex está temporariamente indisponível. O convite continua protegido; tente novamente explicitamente quando estiver conectado.",
    },
    acceptedTitle: "Convite aceito",
    acceptedBody: "Você entrou em %{name}.",
    alreadyMember: "Você já é membro de %{name}.",
    refreshFailed:
      "O convite foi aceito, mas a lista de workspaces não pôde ser atualizada. Reabrir Status tentará novamente.",
    openWorkspace: "Abrir Status",
    failedTitle: "Convite indisponível",
    showWaiting: "Ver o convite pendente",
    empty:
      "Não há nenhum convite pendente. Abra o link no seu e-mail de convite.",
    failures: {
      invalid: "Este link de convite é inválido ou não existe mais.",
      expired:
        "Este convite expirou. Peça a um administrador do workspace para reenviá-lo.",
      "already-accepted": "Este convite de uso único já foi aceito.",
      "plan-limit":
        "O plano atual ou o limite de vagas do workspace não permite aceitar este convite. Peça a um administrador para resolver e reenviar o convite.",
      "email-mismatch":
        "Este convite foi enviado para outro endereço de e-mail. Troque de conta para aceitar o convite.",
      "email-unverified":
        "Verifique o endereço de e-mail da sua conta em dashboard.bex.co e abra o convite novamente.",
      "guest-limit":
        "Um convidado só pode pertencer a um workspace desta organização. Peça a um administrador da organização que altere seu acesso.",
      authorization:
        "Sua conta atual não tem autorização para aceitar este convite.",
      "subject-changed":
        "A conta conectada mudou, então o convite armazenado foi apagado. Abra o link original novamente com a conta pretendida.",
      failed: "O bex recusou este convite. Nenhuma associação foi presumida.",
      storage:
        "Este dispositivo não conseguiu proteger nem apagar o convite. O app não tentará aceitá-lo.",
    },
  },
  workspace: {
    current: "Workspace",
    choose: "Escolher workspace",
    lost: "Esta conta não tem mais acesso a %{name}.",
    switchLabel: "Trocar de workspace. Workspace atual: %{name}",
    confirm: "Trocar",
    cancel: "Cancelar",
    offline:
      "Offline. Exibindo o workspace atual sem dados de tenant em cache.",
    loadingBody: "Verificando sua participação no workspace do bex.",
    switchingTitle: "Trocando de workspace",
    switchingBody: "Limpando o workspace anterior antes de abrir o próximo.",
    emptyTitle: "Ainda não há workspace",
    emptyBody: "Entre ou crie um workspace em bex.co e tente novamente.",
    errorTitle: "Workspace indisponível",
    errorBody: "O bex não conseguiu carregar seu workspace. Tente novamente.",
    offlineTitle: "O workspace precisa de uma conexão",
    offlineBody:
      "Reconecte-se para carregar os dados do workspace com segurança.",
  },
  drawer: {
    openMenu: "Abrir menu",
    openMenuHint: "Mostra seus workspaces e sua conta",
    menuLabel: "Menu de workspaces e conta",
    opened: "Menu aberto",
    closeBackdrop: "Fechar menu",
    workspaces: "Workspaces",
    workspaceRow: "%{name}, %{status}",
    noStatus: "sem função nem plano",
    roles: {
      admin: "Administrador",
      developer: "Desenvolvedor",
      contributor: "Colaborador",
      viewer: "Visualizador",
      billing: "Faturamento",
    },
    plans: {
      hobby: "Hobby",
      pro: "Pro",
      scale: "Scale",
      enterprise: "Enterprise",
      free: "Gratuito",
    },
    signedIn: "Conectado",
    identityLoading: "Carregando sua conta…",
    identityOffline: "Offline — detalhes da conta indisponíveis",
    identityUnavailable: "Detalhes da conta indisponíveis",
    identityRetry: "Tentar novamente",
    identityAccessibility: "Conectado como %{primary} %{secondary}",
    logout: "Sair",
    logoutConfirmTitle: "Sair?",
    logoutConfirmMessage:
      "Você precisará entrar novamente para supervisionar seus workspaces.",
  },
  settings: {
    title: "Configurações",
    open: "Abrir configurações",
    close: "Fechar configurações",
    colorScheme: "Esquema de cores",
    themeSystem: "Sistema",
    themeLight: "Claro",
    themeDark: "Escuro",
    language: "Idioma",
    version: "Versão %{version}",
  },
  deepLink: {
    invalidTitle: "Link do bex inválido",
    invalidBody:
      "Este link não contém um identificador de recurso do bex válido.",
    serviceTitle: "Serviço",
    serviceBody:
      "Os detalhes de supervisão do serviço chegam no próximo marco.",
    sessionTitle: "Sessão de agente",
    sessionBody:
      "Os detalhes de supervisão da sessão chegam com as operações de agente.",
  },
  logs: {
    title: "Logs ao vivo",
    description:
      "Veja os logs recentes (%{types}) e depois acompanhe a saída ao vivo sem abrir um shell.",
    open: "Inspecionar logs",
    back: "Voltar para as evidências do serviço",
    searchLabel: "Buscar logs",
    searchPlaceholder: "Buscar mensagens, ou %{example}",
    pause: "Pausar",
    follow: "Acompanhar",
    storeUnavailable:
      "Estes filtros de log exigem o armazenamento durável de logs.",
    unavailable:
      "Os logs estão indisponíveis. Verifique sua conexão e tente novamente.",
    empty: "Nenhuma linha de log neste intervalo.",
    emptySearch:
      "Nenhuma linha de log neste intervalo corresponde a esta busca.",
    searchHelp:
      "As palavras buscam apenas na mensagem de uma linha. Filtros para o restante: %{fields}. Exemplo: %{example}",
    searchRequests:
      "Para buscar requisições por caminho ou status, escolha “%{type}”.",
    invalidSearch:
      "Esta busca não é válida. Verifique o texto depois de cada dois-pontos e entre barras.",
    updating: "Atualizando resultados…",
    skipped:
      "Chegaram linhas demais durante a pausa. Apenas as mais recentes são exibidas.",
    type: {
      all: "Todos",
      app: "App",
      build: "Build",
      predeploy: "Pré-deploy",
      request: "Requisição",
    },
    phase: {
      idle: "Acompanhamento de logs parado",
      catching_up: "Carregando logs recentes…",
      connecting: "Conectando aos logs ao vivo…",
      live: "Ao vivo",
      reconnecting: "Reconectando aos logs ao vivo…",
      polling: "Atualiza a cada poucos segundos",
      error: "Acompanhamento de logs indisponível",
    },
  },
  common: {
    back: "Voltar",
    cancel: "Cancelar",
    notFoundTitle: "Esta tela não existe",
    crashTitle: "Esta tela parou de funcionar",
    crashBody: "O erro é do app, não dos seus serviços. Tente novamente.",
    backToStatus: "Voltar para Status",
    seeAll: "Ver tudo",
    notEnoughChartData: "Dados insuficientes",
  },
};
