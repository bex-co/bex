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
    unconfirmedTitle: "Acesso não confirmado",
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
      plan_fee_microusd: "Mensalidade do plano",
      plan_fee_waived_microusd:
        "Mensalidade isenta (sem serviços nem atividade)",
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
    empty: "Nenhum uso neste mês até agora.",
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
    bodyWithoutLogs:
      "Escolha um serviço para inspecionar deploys, eventos e métricas.",
    bodyState: "Escolha um serviço para ver seu estado atual.",
    noServices: "Nenhum serviço",
    noServicesBody:
      "Os serviços são criados em dashboard.bex.co e depois aparecem aqui.",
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
    emptyBody:
      "Os serviços e bancos de dados são criados em dashboard.bex.co e depois aparecem aqui.",
    emptyFilter: "Nenhum recurso corresponde a este filtro.",
    ungrouped: "Recursos do workspace",
    resourceAccessibility: "%{name}, %{type}, status %{status}",
  },
  service: {
    title: "Serviço",
    overview: "Estado atual",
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
    description: "Execuções recentes e tempos informados pelo servidor.",
    replacesRun:
      " Executar agora substitui qualquer execução atualmente ativa.",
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
    current: "atual %{value}",
    samples: "amostras na última hora: %{points}",
  },
  events: {
    unknown: "Evento: %{type}",
    noType: "tipo desconhecido",
    by: "por %{person}",
    byYou: "por você",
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
  deploys: {
    reasons: {
      http_port_waiting:
        "Aguardando o contêiner iniciar antes de detectar sua porta HTTP",
      http_port_detecting: "Detectando a porta HTTP do contêiner",
      http_port_limit:
        "A porta HTTP detectada excede o limite de 75 portas do serviço; defina PORT explicitamente",
      http_port_detected: "HTTP detectado na porta %{port}; atendendo por ela",
      http_port_not_answering:
        "A porta %{port} aceitou uma conexão, mas ainda não respondeu HTTP; continuando a varredura enquanto o contêiner inicia",
      http_port_none_yet:
        "Nenhuma porta responde HTTP ainda; continuando a varredura enquanto o contêiner inicia",
      http_port_fallback:
        "Nenhuma porta respondeu HTTP; usando a porta de fallback %{port}. Defina PORT como o listener HTTP se ele escutar em outra porta",
      http_port_localhost_only:
        "Nenhuma porta aberta foi detectada em 0.0.0.0, mas há portas abertas em localhost (%{ports}); faça o servidor escutar o host 0.0.0.0. Continuando a varredura enquanto o contêiner inicia",
      http_port_none_http:
        "Há portas abertas em 0.0.0.0 (%{ports}), mas nenhuma responde HTTP ainda; continuando a varredura enquanto o contêiner inicia. Se o serviço não precisa receber tráfego HTTP público, crie um Private Service",
      image_not_found:
        "A imagem %{image} não foi encontrada no registry: o repositório ou a tag não existe. Verifique a URL e a tag da imagem, ou faça deploy de um digest que exista",
      image_credential_refused:
        "%{host} recusou a credencial de registro deste serviço para a imagem %{image} (HTTP %{status}). Verifique o usuário e o token da credencial, ou remova a credencial deste serviço para baixar uma imagem pública anonimamente",
      image_access_refused:
        "O registry recusou o acesso à imagem %{image}. Se a imagem for privada, adicione uma credencial de registro para %{host} a este serviço",
      image_source_credential_refused:
        "%{host} recusou a credencial de registro da fonte de build deste serviço para a imagem %{image} (HTTP %{status}). Verifique o usuário e o token da credencial, ou remova a credencial da fonte de build para baixar uma imagem pública anonimamente",
      image_source_access_refused:
        "O registry recusou o acesso à imagem %{image}. Se a imagem for privada, adicione uma credencial de registro para %{host} à fonte de build deste serviço",
      image_read_refused:
        "O registry recusou a leitura da imagem %{image} (HTTP %{status}). Verifique a URL e a tag da imagem",
      image_registry_unreachable:
        "O registry %{host} não respondeu à leitura da imagem %{image} por %{minutes} minutos. Aguarde e faça o deploy novamente, ou verifique a página de status do provedor do registry",
      image_registry_unavailable:
        "O registry %{host} está indisponível e não conseguiu servir a imagem %{image}. Aguarde e faça o deploy novamente, ou verifique a página de status do provedor do registry",
      image_registry_rate_limited:
        "O registry %{host} limitou o pull da imagem %{image} pelo limite de requisições (HTTP 429). Aguarde o limite ser redefinido, use uma credencial de registry de uma conta com limite maior ou espelhe a imagem em outro registry",
      image_pull_internal_retrying:
        "Não foi possível fazer o pull da imagem %{image} por um erro interno do sistema, não por um problema no seu código ou nas suas configurações. O pull é tentado novamente",
      image_pull_internal_failed:
        "Não foi possível fazer o pull da imagem %{image} por um erro interno do sistema, não por um problema no seu código ou nas suas configurações. Faça o deploy novamente para tentar outra vez",
      image_too_large:
        "A imagem %{image} tem %{size} GB compactada, acima do limite de 10 GB para o tamanho compactado de uma imagem. Reduza o tamanho da imagem, por exemplo com um build multiestágio ou uma imagem base menor, e faça o deploy novamente",
      image_platform_unsupported:
        "A imagem %{image} não foi compilada para %{platform}, a plataforma em que os serviços são executados. Compile-a para essa plataforma, por exemplo com docker build --platform %{platform}, envie-a e faça o deploy novamente",
      image_unreadable:
        "Não foi possível ler a imagem %{image}: %{cause}. Verifique a imagem e o registry dela, envie a imagem novamente se ela estiver danificada e faça o deploy novamente",
      image_user_unknown:
        "A imagem %{image} configura o usuário %{user}, que não pôde ser encontrado em /etc/passwd nem em /etc/group da imagem. Defina USER como um uid:gid numérico ou um usuário definido na imagem e faça o deploy novamente",
      image_unavailable_serving:
        "%{cause}. As instâncias em execução não são afetadas, mas qualquer ação que faça o pull da imagem novamente, como um reinício ou um aumento de escala, falhará até que a imagem esteja acessível de novo",
      build_timed_out:
        "O build não terminou dentro da janela de build; verifique os logs de build",
      build_out_of_memory:
        "A memória se esgotou (mais de %{memory} em uso) ao compilar seu código. Reduza a memória que seu build usa: tire dele o trabalho de que não precisa, como a verificação de tipos, ou limite o heap de um build Node.js com NODE_OPTIONS=--max-old-space-size",
      pre_deploy_timed_out:
        "O comando de pré-deploy não terminou dentro da janela; verifique os logs de pré-deploy",
      health_timed_out:
        "O deploy não ficou saudável dentro da janela do health gate; verifique os logs do serviço",
      startup_out_of_memory:
        "A instância ficou sem memória durante a inicialização (limite de %{memory} no plano de computação; código de saída %{code}) — reduza o uso de memória ou escolha um plano de computação maior",
      startup_crash_restarting:
        "O contêiner encerrou logo após iniciar e está reiniciando repetidamente (último código de saída %{code}) — verifique os logs do serviço para ver a saída da falha.%{hint}",
      startup_crash_stopped:
        "O contêiner encerrou logo após iniciar e sua instância parou (último código de saída %{code}) — verifique os logs do serviço para ver a saída da falha.%{hint}",
      startup_early_exit_restarting:
        'O contêiner encerrou logo após iniciar e está reiniciando repetidamente (último código de saída 0): o processo encerrou "com sucesso", mas cedo demais. Um serviço roda continuamente e não deve encerrar até receber SIGTERM; use um Cron Job para uma tarefa que termina quando seu trabalho acaba. Verifique nos logs do serviço por que ele encerrou.%{hint}',
      startup_early_exit_stopped:
        'O contêiner encerrou logo após iniciar e sua instância parou (último código de saída 0): o processo encerrou "com sucesso", mas cedo demais. Um serviço roda continuamente e não deve encerrar até receber SIGTERM; use um Cron Job para uma tarefa que termina quando seu trabalho acaba. Verifique nos logs do serviço por que ele encerrou.%{hint}',
      start_program_missing:
        'O contêiner não pôde iniciar: o programa de inicialização "%{program}" não existe nesta imagem. O programa nunca rodou, então não há saída da aplicação nos logs. Verifique o comando do Docker e o entrypoint da imagem.',
      start_program_not_executable:
        'O contêiner não pôde iniciar: o programa de inicialização "%{program}" não é executável nesta imagem. O programa nunca rodou, então não há saída da aplicação nos logs. Verifique o comando do Docker e o entrypoint da imagem.',
      start_program_not_executed:
        'O contêiner não pôde iniciar: o runtime de contêineres não conseguiu executar o programa de inicialização "%{program}". O programa nunca rodou, então não há saída da aplicação nos logs. Verifique o comando do Docker e o entrypoint da imagem.',
      start_shell_missing:
        'O contêiner não pôde iniciar: o programa de inicialização "%{program}" não existe nesta imagem. O programa nunca rodou, então não há saída da aplicação nos logs. Um comando do Docker roda por meio de %{program} -c: remova o comando do Docker para usar o programa padrão da imagem ou use uma imagem que inclua %{program}.',
      start_shell_not_executable:
        'O contêiner não pôde iniciar: o programa de inicialização "%{program}" não é executável nesta imagem. O programa nunca rodou, então não há saída da aplicação nos logs. Um comando do Docker roda por meio de %{program} -c: remova o comando do Docker para usar o programa padrão da imagem ou use uma imagem que inclua %{program}.',
      start_shell_not_executed:
        'O contêiner não pôde iniciar: o runtime de contêineres não conseguiu executar o programa de inicialização "%{program}". O programa nunca rodou, então não há saída da aplicação nos logs. Um comando do Docker roda por meio de %{program} -c: remova o comando do Docker para usar o programa padrão da imagem ou use uma imagem que inclua %{program}.',
      start_environment_too_large:
        'O contêiner não pôde iniciar: o ambiente é grande demais para iniciar "%{program}": uma variável pode ter no máximo 128 KiB e o ambiente inteiro, cerca de 2 MiB. O programa nunca rodou, então não há saída da aplicação nos logs. Mova os valores grandes para arquivos secretos ou desvincule um grupo de ambiente.',
      start_could_not_launch:
        "O contêiner não pôde iniciar: o runtime de contêineres não conseguiu iniciar o programa de inicialização. O programa nunca rodou, então não há saída da aplicação nos logs. Verifique o comando do Docker e o entrypoint da imagem.",
      probe_http_waiting:
        "O contêiner está em execução, mas o health check %{kind} ainda não teve sucesso, então o rollout está aguardando: GET %{path} na porta %{port}. Verifique se o caminho retorna um status 2xx ou 3xx na porta do próprio serviço.%{hint}",
      probe_http_waiting_restarted:
        "O contêiner está em execução, mas o health check %{kind} ainda não teve sucesso, então o rollout está aguardando: GET %{path} na porta %{port}. O health check de liveness já reiniciou o contêiner %{restarts} vez(es), então a verificação está falhando, e não apenas lenta. Verifique se o caminho retorna um status 2xx ou 3xx na porta do próprio serviço.%{hint}",
      probe_http_failed:
        "O contêiner está em execução, mas o health check %{kind} nunca teve sucesso dentro da janela de rollout, então o deploy falhou: GET %{path} na porta %{port}. Verifique se o caminho retorna um status 2xx ou 3xx na porta do próprio serviço.%{hint}",
      probe_http_failed_restarted:
        "O contêiner está em execução, mas o health check %{kind} nunca teve sucesso dentro da janela de rollout, então o deploy falhou: GET %{path} na porta %{port}. O health check de liveness já reiniciou o contêiner %{restarts} vez(es), então a verificação está falhando, e não apenas lenta. Verifique se o caminho retorna um status 2xx ou 3xx na porta do próprio serviço.%{hint}",
      probe_tcp_waiting:
        "O contêiner está em execução, mas o health check %{kind} ainda não teve sucesso, então o rollout está aguardando: uma conexão TCP com a porta %{port}. Nenhum Health Check Path está definido, então a verificação é uma conexão TCP, que apenas pergunta se o processo está escutando nessa porta.%{hint}",
      probe_tcp_waiting_restarted:
        "O contêiner está em execução, mas o health check %{kind} ainda não teve sucesso, então o rollout está aguardando: uma conexão TCP com a porta %{port}. O health check de liveness já reiniciou o contêiner %{restarts} vez(es), então a verificação está falhando, e não apenas lenta. Nenhum Health Check Path está definido, então a verificação é uma conexão TCP, que apenas pergunta se o processo está escutando nessa porta.%{hint}",
      probe_tcp_failed:
        "O contêiner está em execução, mas o health check %{kind} nunca teve sucesso dentro da janela de rollout, então o deploy falhou: uma conexão TCP com a porta %{port}. Nenhum Health Check Path está definido, então a verificação é uma conexão TCP, que apenas pergunta se o processo está escutando nessa porta.%{hint}",
      probe_tcp_failed_restarted:
        "O contêiner está em execução, mas o health check %{kind} nunca teve sucesso dentro da janela de rollout, então o deploy falhou: uma conexão TCP com a porta %{port}. O health check de liveness já reiniciou o contêiner %{restarts} vez(es), então a verificação está falhando, e não apenas lenta. Nenhum Health Check Path está definido, então a verificação é uma conexão TCP, que apenas pergunta se o processo está escutando nessa porta.%{hint}",
      rollout_deadline_exceeded:
        "O rollout não ficou saudável dentro do prazo de progresso",
      pre_deploy_window_exceeded:
        "O comando de pré-deploy não terminou dentro da janela de %{minutes} minutos; verifique os logs de pré-deploy",
      pre_deploy_out_of_memory:
        "O comando de pré-deploy ficou sem memória (código de saída %{code}); verifique os logs de pré-deploy",
      pre_deploy_exited:
        "O comando de pré-deploy terminou com o código %{code}; verifique os logs de pré-deploy",
      pre_deploy_failed:
        "O comando de pré-deploy falhou; verifique os logs de pré-deploy",
      pre_deploy_could_not_launch:
        "O comando de pré-deploy não pôde iniciar: o runtime de contêineres não conseguiu executar seu programa; o programa nunca rodou, então não há logs de pré-deploy",
      pre_deploy_program_missing:
        'O comando de pré-deploy não pôde iniciar: o programa "%{program}" não existe nesta imagem; o programa nunca rodou, então não há logs de pré-deploy',
      pre_deploy_program_not_executable:
        'O comando de pré-deploy não pôde iniciar: o programa "%{program}" não é executável nesta imagem; o programa nunca rodou, então não há logs de pré-deploy',
      pre_deploy_program_not_executed:
        'O comando de pré-deploy não pôde iniciar: o runtime de contêineres não conseguiu executar "%{program}"; o programa nunca rodou, então não há logs de pré-deploy',
      build_never_started: "O build nunca iniciou: %{cause}",
      build_abandoned:
        "O build não terminou dentro da janela de build, e o registro App deste serviço não pôde ser lido para explicar o motivo",
      deploy_abandoned:
        "O deploy não terminou dentro da janela, e o registro App deste serviço não pôde ser lido para explicar o motivo",
      platform_error:
        "O bex não pôde aplicar esta release por um erro da plataforma, não por um problema no seu código ou nas suas configurações. Entre em contato com o suporte informando a referência %{ref}",
      probe_other_waiting:
        "O contêiner está em execução, mas o health check %{kind} ainda não teve sucesso, então o rollout está aguardando: o health check configurado. Verifique se o caminho retorna um status 2xx ou 3xx na porta do próprio serviço.%{hint}",
      probe_other_waiting_restarted:
        "O contêiner está em execução, mas o health check %{kind} ainda não teve sucesso, então o rollout está aguardando: o health check configurado. O health check de liveness já reiniciou o contêiner %{restarts} vez(es), então a verificação está falhando, e não apenas lenta. Verifique se o caminho retorna um status 2xx ou 3xx na porta do próprio serviço.%{hint}",
      probe_other_failed:
        "O contêiner está em execução, mas o health check %{kind} nunca teve sucesso dentro da janela de rollout, então o deploy falhou: o health check configurado. Verifique se o caminho retorna um status 2xx ou 3xx na porta do próprio serviço.%{hint}",
      probe_other_failed_restarted:
        "O contêiner está em execução, mas o health check %{kind} nunca teve sucesso dentro da janela de rollout, então o deploy falhou: o health check configurado. O health check de liveness já reiniciou o contêiner %{restarts} vez(es), então a verificação está falhando, e não apenas lenta. Verifique se o caminho retorna um status 2xx ou 3xx na porta do próprio serviço.%{hint}",
      probe_open_port_waiting:
        "O contêiner está em execução, mas o health check %{kind} ainda não teve sucesso, então o rollout está aguardando: uma conexão TCP com qualquer porta aberta da instância. Nenhum Health Check Path está definido, então a verificação é uma conexão TCP, que apenas pergunta se o processo está escutando em pelo menos uma porta.%{hint}",
      probe_open_port_waiting_restarted:
        "O contêiner está em execução, mas o health check %{kind} ainda não teve sucesso, então o rollout está aguardando: uma conexão TCP com qualquer porta aberta da instância. O health check de liveness já reiniciou o contêiner %{restarts} vez(es), então a verificação está falhando, e não apenas lenta. Nenhum Health Check Path está definido, então a verificação é uma conexão TCP, que apenas pergunta se o processo está escutando em pelo menos uma porta.%{hint}",
      probe_open_port_failed:
        "O contêiner está em execução, mas o health check %{kind} nunca teve sucesso dentro da janela de rollout, então o deploy falhou: uma conexão TCP com qualquer porta aberta da instância. Nenhum Health Check Path está definido, então a verificação é uma conexão TCP, que apenas pergunta se o processo está escutando em pelo menos uma porta.%{hint}",
      probe_open_port_failed_restarted:
        "O contêiner está em execução, mas o health check %{kind} nunca teve sucesso dentro da janela de rollout, então o deploy falhou: uma conexão TCP com qualquer porta aberta da instância. O health check de liveness já reiniciou o contêiner %{restarts} vez(es), então a verificação está falhando, e não apenas lenta. Nenhum Health Check Path está definido, então a verificação é uma conexão TCP, que apenas pergunta se o processo está escutando em pelo menos uma porta.%{hint}",
      hint_image_default_port:
        " Nada aceitou uma conexão TCP na porta %{port}, o padrão porque a imagem não declara portas TCP. O servidor deve escutar o host 0.0.0.0 na porta de PORT (%{port}).",
      hint_image_declared_ports:
        " Nada aceitou uma conexão TCP na porta %{port}, a porta principal escolhida entre as portas TCP declaradas pela imagem (%{ports}). Faça o servidor escutar 0.0.0.0 em uma dessas portas, ou defina a variável de ambiente PORT como a porta em que ele escuta.",
      hint_web_image_declared_ports:
        " Nada aceitou uma conexão TCP na porta %{port}, a porta principal escolhida entre as portas TCP declaradas pela imagem (%{ports}). O servidor deve escutar o host 0.0.0.0 na porta de PORT (%{env}) ou em uma das portas declaradas pela imagem.",
      hint_env_port_only:
        " Nada aceitou uma conexão TCP na porta %{port}, definida pela variável de ambiente PORT do serviço; a imagem não declara nenhuma outra porta TCP. Faça o servidor escutar 0.0.0.0 na porta %{port}, ou defina a variável de ambiente PORT como a porta em que ele escuta.",
      hint_env_port_closed:
        " Nada aceitou uma conexão TCP na porta %{port}, definida pela variável de ambiente PORT do serviço. Vincule o servidor a 0.0.0.0 na porta %{port} ou altere a variável de ambiente PORT para a porta em que ele escuta.",
      hint_last_result: " Último resultado: %{result}.",
      hint_configured_port_only:
        " Nada aceitou uma conexão TCP na porta %{port}, definida pela porta configurada do serviço; a imagem não declara nenhuma outra porta TCP. Faça o servidor escutar 0.0.0.0 na porta %{port}, ou defina a variável de ambiente PORT como a porta em que ele escuta.",
      hint_env_port_declared:
        " Nada aceitou uma conexão TCP na porta %{port}, definida pela variável de ambiente PORT do serviço; a imagem declara portas TCP (%{ports}). Altere a variável de ambiente PORT para a porta em que ele escuta, ou remova-a para usar a porta da imagem.",
      hint_configured_port_declared:
        " Nada aceitou uma conexão TCP na porta %{port}, definida pela porta configurada do serviço; a imagem declara portas TCP (%{ports}). Defina a variável de ambiente PORT como a porta em que ele escuta.",
      hint_background_worker:
        " Se o serviço não precisa receber tráfego em nenhuma porta, crie um Background Worker.",
      hint_no_http_discovered:
        " Nenhuma porta respondeu HTTP durante a descoberta na inicialização.",
      hint_listening: " O processo está escutando na porta %{port}.",
      hint_listening_adopted:
        " O processo está escutando na porta %{port}, que o serviço agora usa.",
      hint_listening_ports:
        " O processo está escutando nas portas %{ports}, e não na porta %{port}; defina a variável de ambiente PORT como a que atende HTTP.",
      hint_listening_primary:
        " O processo está escutando na porta %{port}, que o serviço agora usa como porta principal.",
      hint_no_open_port:
        " Nenhuma porta aberta foi detectada na instância: o servidor deve escutar o host 0.0.0.0 na porta de PORT (%{port}).",
      hint_no_open_port_before:
        " Nenhuma porta aberta foi detectada na instância: o servidor deve escutar o host 0.0.0.0 na porta de PORT (%{port}); antes ele escutava na porta %{previous}.",
      hint_no_open_service_port:
        " Nenhuma porta aberta foi detectada na instância: o servidor deve escutar o host 0.0.0.0 na porta do serviço (%{port}).",
      hint_no_open_port_localhost:
        " Nenhuma porta aberta foi detectada em 0.0.0.0, mas há portas abertas em localhost (%{ports}): o servidor deve escutar o host 0.0.0.0 na porta de PORT (%{port}).",
      hint_no_open_http_port:
        " Há portas abertas em 0.0.0.0 (%{ports}), mas nenhuma responde HTTP: o servidor deve servir HTTP na porta de PORT (%{port}). Se o serviço não precisa receber tráfego HTTP público, crie um Private Service.",
      hint_reserved_port:
        " O processo serve HTTP na porta %{reserved}, que é reservada: vincule o servidor a 0.0.0.0 na porta de PORT (%{port}). As portas reservadas são 18012, 18013 e 19099.",
      hint_crash_port_bind:
        " Se a falha for de vinculação de porta: o processo deve escutar em $PORT (%{port}).",
      hint_early_exit_port:
        " O servidor deve continuar escutando em $PORT (%{port}) até receber SIGTERM.",
      queued_build_limit:
        "%{noun} tem %{active}/%{limit} builds simultâneos ativos; aguardando uma vaga",
      queued_cluster_full:
        "A capacidade de build do cluster está esgotada; aguardando uma vaga",
      queued_slot_taken:
        "Um despacho simultâneo ocupou a última vaga de build; aguardando uma vaga",
      queued_database:
        "Aguardando o banco de dados vinculado %{database} ficar disponível antes do build",
      queued_key_value:
        "Aguardando o Key Value vinculado %{keyvalue} ficar disponível antes do build",
      queued_service:
        "Aguardando o serviço vinculado %{service} entrar no ar antes do build",
      queued_datastore:
        "Aguardando os detalhes de conexão de um datastore vinculado antes do build",
      waiting_database:
        "Aguardando o banco de dados vinculado %{database} ficar disponível",
      waiting_key_value:
        "Aguardando o Key Value vinculado %{keyvalue} ficar disponível",
      waiting_service: "Aguardando o serviço vinculado %{service} entrar no ar",
      queued_build_credential:
        "Aguardando o registry aceitar a credencial de build deste app",
      queued_pull_credential:
        "Aguardando o registry aceitar a credencial de pull deste app",
      queued_capacity: "Aguardando capacidade de build: %{detail}",
      queued_capacity_pod:
        "Aguardando capacidade de build: job de build despachado; aguardando a criação do pod de build",
      queued_capacity_no_node:
        "Aguardando capacidade de build: nenhum nó de build tem espaço para ele ainda",
      queued_capacity_short:
        "Aguardando capacidade de build: nenhum nó de build tem espaço para ele ainda (sem %{resources} livre suficiente)",
    },
    reasonParams: {
      kind: { startup: "de inicialização", readiness: "de prontidão" },
      noun: { workspace: "o workspace" },
    },
  },
  datastores: {
    overview: "Estado atual",
    postgres: "Postgres",
    keyValue: "Key Value",
    plan: "Plano",
    id: "ID do recurso",
    loadError:
      "Este datastore não pôde ser atualizado. O estado exibido pode estar desatualizado; puxe para baixo para tentar novamente.",
    notFoundTitle: "Datastore não encontrado",
    notFoundBody:
      "Este datastore não existe neste workspace ou você não tem acesso a ele.",
  },
  dataCenter: {
    label: "Centro de dados",
    names: { fsn1: "Falkenstein, Alemanha" },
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
    suspended: "Retome a instância de Key Value para ver seus insights.",
    connectionHealth: "Disponibilidade (não é um ping de protocolo)",
    storage: "Armazenamento usado / capacidade",
    noDisk: "Instâncias gratuitas de Key Value não persistem dados em disco",
    memory: "Memória usada",
    connections: "Clientes conectados",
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
        "Nenhuma resposta chegou, e a ação pode ter sido efetivada. Atualize o estado do servidor antes de criar outra confirmação.",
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
      failureReasons: {
        AGENT_SESSION_STARTER_LOST_ACCESS:
          "Parou porque a pessoa que iniciou este turno não pode mais iniciar turnos do agente neste workspace. Um desenvolvedor ou administrador pode enviar uma mensagem para continuar.",
      },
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
    signInError: "O login não foi concluído. Tente novamente.",
    signInOffline:
      "O login não foi concluído. Verifique sua conexão e tente novamente.",
    signInUnsaved:
      "Este dispositivo não conseguiu guardar seu login, por isso ele foi encerrado. Tente novamente. Se isto aparecer de novo, reinicie o dispositivo.",
    signInExpired:
      "Este login demorou demais e foi encerrado. Se você acabou de se cadastrar, sua conta já existe. Entre com ela agora.",
    callbackTitle: "Concluindo o login",
    callbackBody: "Protegendo sua sessão e abrindo o bex.",
    expiredTitle: "A sessão precisa de uma conexão",
    expiredBody:
      "Seu token de acesso expirou enquanto o bex estava offline. Reconecte-se para atualizá-lo com segurança.",
    unansweredTitle: "Não foi possível renovar a sessão",
    unansweredBody:
      "O servidor não confirmou sua sessão. O bex continua tentando sozinho e abre novamente quando conseguir.",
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
    olderNotLoaded: "Não foi possível carregar as entradas anteriores.",
    notEnoughChartData: "Dados insuficientes",
  },
};
