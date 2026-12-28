const ptDeploys: Record<string, string> = {
  "deploys.statusCreated": "Iniciado",
  "deploys.statusQueued": "Na fila",
  "deploys.statusBuildInProgress": "Fazendo build",
  "deploys.statusBuildFailed": "Falha no build",
  "deploys.statusPreDeployInProgress": "Pré-deploy",
  "deploys.statusPreDeployFailed": "Falha no pré-deploy",
  "deploys.statusUpdateInProgress": "Em andamento",
  "deploys.statusUpdateFailed": "Falhou",
  "deploys.statusLive": "No ar",
  "deploys.statusCanceled": "Cancelado",
  "deploys.statusDeactivated": "Deploy bem-sucedido",
  "deploys.statusDeployFailed": "Deploy com falha",
  "deploys.listCanceledWhenStarted": "Cancelado quando {deploy} foi iniciado",
  "deploys.listCanceledWhenNewerStarted":
    "Cancelado quando um deploy mais recente foi iniciado",
  "deploys.statusUnknown": "Desconhecido",
  "deploys.imageDigestCopy": "Copiar digest da imagem",
  "deploys.imageDigestCopied": "Digest da imagem copiado",
  "deploys.imageDigestCopyError":
    "Não foi possível copiar para a área de transferência",
  "deploys.duration": "Duração",
  "deploys.factStatus": "Status",
  "deploys.factDeployed": "Implantado",
  "deploys.factSource": "Origem",
  "deploys.factScaling": "Escalonamento",
  "deploys.scalingInstances_one": "{deployed} de {total} instância",
  "deploys.scalingInstances_many": "{deployed} de {total} de instâncias",
  "deploys.scalingInstances_other": "{deployed} de {total} instâncias",
  "deploys.factPreDeploy": "Pré-deploy",
  "deploys.factImage": "Imagem",
  "deploys.preDeployRunning": "Em execução",
  "deploys.preDeploySucceeded": "Bem-sucedido",
  "deploys.preDeployFailed": "Falhou",
  "deploys.preDeployCanceled": "Cancelado",
  "deploys.idLabel": "ID do deploy",
  "deploys.idCopyFailed": "Não foi possível copiar o ID do deploy",
  "deploys.loadErrorTitle": "Não foi possível carregar este deploy",
  "deploys.loadErrorBody":
    "Não foi possível ler este deploy agora. O deploy em si não foi afetado.",
  "deploys.durationActive": "Em andamento",
  "deploys.deployedAt": "Deploy feito {timestamp}",
  "deploys.createdAt": "Criado {timestamp}",
  "deploys.canceledAt": "Cancelado {timestamp}",
  "deploys.failedAt": "Falhou {timestamp}",
  "deploys.listTriggeredBy": "por {user}",
  "deploys.listTriggeredByYou": "por você",
  "deploys.notYet": "—",
  "deploys.triggerCreate": "Primeiro deploy",
  "deploys.triggerApi": "Deploy via API",
  "deploys.triggerManual": "Deploy manual",
  "deploys.triggerRollback": "Rollback para {deployId}",
  "deploys.triggerManualBy": "Deploy manual pelo painel",
  "deploys.triggerManualByYou": "Deploy manual feito por você pelo painel",
  "deploys.triggerApiBy": "Deploy feito via API",
  "deploys.triggerApiByYou": "Deploy feito por você via API",
  "deploys.triggerRollbackBy": "Rollback feito pelo painel",
  "deploys.triggerRollbackByYou": "Rollback feito por você pelo painel",
  "deploys.triggerApiViaClientBy": "Deploy feito via {client}",
  "deploys.triggerApiViaClientByYou": "Deploy feito por você via {client}",
  "deploys.triggerRollbackApiBy": "Rollback feito via API",
  "deploys.triggerRollbackApiByYou": "Rollback feito por você via API",
  "deploys.triggerRollbackViaClientBy": "Rollback feito via {client}",
  "deploys.triggerRollbackViaClientByYou":
    "Rollback feito por você via {client}",
  "deploys.triggerConfigChangeBy": "Ambiente atualizado",
  "deploys.triggerConfigChangeByYou": "Ambiente atualizado por você",
  "deploys.triggerDeployHook": "Deploy Hook",
  "deploys.triggerBlueprint": "Sincronização do Blueprint",
  "deploys.triggerNewCommit": "Novo commit",
  "deploys.triggerConfigChange": "Alteração de configuração",
  "deploys.triggerSettingsChange": "Alteração de configurações",
  "deploys.triggerRestart": "Reinício",
  "deploys.triggerServiceResumed": "Serviço retomado",
  "deploys.triggerDeployedByRender": "Rebuild da plataforma",
  "deploys.logTypeFilter": "Tipo de log",
  "deploys.logTypeAll": "Todos os logs",
  "deploys.logTypeApp": "Logs da aplicação",
  "deploys.logTypeBuild": "Logs de build",
  "deploys.buildLogsStoreUnavailable":
    "Os logs de build históricos não estão disponíveis",
  "deploys.buildLogsStoreUnavailableBody":
    "Este dashboard não está conectado a um armazenamento de logs durável. Os logs da aplicação ainda podem aparecer para este deploy.",
  "deploys.detailRefreshError":
    "Não foi possível atualizar este deploy. Exibindo os últimos detalhes carregados.",
  "deploys.logStepEndMissing":
    "Este deploy foi cancelado antes de a etapa de pré-deploy terminar, e o horário de conclusão da etapa não foi registrado, então a saída posterior pode ficar fora desta janela. Escolha um intervalo maior em Opções de log para vê-la.",
  "deploys.logStepEndUnavailable":
    "Não foi possível verificar quando a etapa de pré-deploy deste deploy terminou, então a saída posterior da etapa pode ficar fora desta janela. Tente novamente ou escolha um intervalo maior em Opções de log.",
  "deploys.timelineTitle": "Linha do tempo de status",
  "deploys.timelineCreated": "Deploy criado",
  "deploys.timelineStarted": "Deploy iniciado",
  "deploys.timelineInProgress": "Deploy em andamento",
  "deploys.timelineLive": "Deploy no ar",
  "deploys.timelineFailed": "Deploy falhou",
  "deploys.timelineCanceled": "Deploy cancelado",
  "deploys.timelineDeactivated": "Deploy bem-sucedido",
  "deploys.timelineEventsUnavailable":
    "Os eventos do serviço não estão disponíveis; exibindo apenas os horários do deploy.",
  "deploys.deploysManualTitle": "Os deploys são manuais",
  "deploys.deploysManualBody":
    "O bex não recebe os pushes deste repositório, então eles não fazem deploy deste serviço. Faça o deploy manualmente ou com o Deploy Hook, ou conecte o repositório pelo app do GitHub.",
  "deploys.deploysManualBodyCron":
    "O bex não recebe os pushes deste repositório, então eles não fazem deploy deste cron job. Faça o deploy com Build manual ou conecte o repositório pelo app do GitHub.",
  "deploys.columnDeploy": "Deploy",
  "deploys.columnTrigger": "Gatilho",
  "deploys.columnDuration": "Duração",
  "deploys.columnActions": "Ações",
  "deploys.listEmpty": "Nenhum deploy ainda.",
  "deploys.listEmptyFiltered":
    "Nenhum deploy corresponde ao status selecionado.",
  "deploys.listStatusFilterLabel": "Filtrar por status",
  "deploys.listStatusAll": "Todos os status",
  "deploys.listSearchPlaceholder": "Pesquisar deploys e commits",
  "deploys.listSearchLabel": "Pesquisar deploys e commits carregados",
  "deploys.manualBuild": "Build manual",
  "deploys.listClearSearch": "Limpar busca",
  "deploys.listMatchCount": "Correspondências: {matched} de {total} carregados",
  "deploys.listLoadErrorTitle": "Não foi possível carregar os deploys",
  "deploys.listLoadErrorBody":
    "Seus deploys não foram afetados. Verifique sua conexão e tente novamente.",
  "deploys.listEmptySearch":
    "Nenhum deploy carregado corresponde à sua pesquisa.",
  "deploys.listCount_one": "{count} deploy",
  "deploys.listCount_many": "{count} de deploys",
  "deploys.listCount_other": "{count} deploys",
  "deploys.listCountLoaded_one": "{count} deploy carregado",
  "deploys.listCountLoaded_many": "{count} de deploys carregados",
  "deploys.listCountLoaded_other": "{count} deploys carregados",
  "deploys.listLoadMore": "Carregar mais",
  "deploys.listLoadMoreError":
    "Não foi possível carregar deploys mais antigos.",
  "deploys.logRangeLabel": "Intervalo de tempo",
  "deploys.logRangeDeploy": "Janela do deploy",
  "deploys.logRangeLast15m": "Últimos 15 minutos",
  "deploys.logRangeLast1h": "Última hora",
  "deploys.logRangeLast6h": "Últimas 6 horas",
  "deploys.logRangeLast24h": "Últimas 24 horas",
  "deploys.logRangeLast7d": "Últimos 7 dias",
  "deploys.logWrap": "Quebrar linhas",
  "deploys.logTimestamps": "Mostrar timestamps",
  "deploys.reason.http_port_waiting":
    "Aguardando o contêiner iniciar antes de detectar sua porta HTTP",
  "deploys.reason.http_port_detecting": "Detectando a porta HTTP do contêiner",
  "deploys.reason.http_port_limit":
    "A porta HTTP detectada excede o limite de 75 portas do serviço; defina PORT explicitamente",
  "deploys.reason.http_port_detected":
    "HTTP detectado na porta {port}; atendendo por ela",
  "deploys.reason.http_port_not_answering":
    "A porta {port} aceitou uma conexão, mas ainda não respondeu HTTP; continuando a varredura enquanto o contêiner inicia",
  "deploys.reason.http_port_none_yet":
    "Nenhuma porta responde HTTP ainda; continuando a varredura enquanto o contêiner inicia",
  "deploys.reason.http_port_fallback":
    "Nenhuma porta respondeu HTTP; usando a porta de fallback {port}. Defina PORT como o listener HTTP se ele escutar em outra porta",
  "deploys.reason.http_port_localhost_only":
    "Nenhuma porta aberta foi detectada em 0.0.0.0, mas há portas abertas em localhost ({ports}); faça o servidor escutar o host 0.0.0.0. Continuando a varredura enquanto o contêiner inicia",
  "deploys.reason.http_port_none_http":
    "Há portas abertas em 0.0.0.0 ({ports}), mas nenhuma responde HTTP ainda; continuando a varredura enquanto o contêiner inicia. Se o serviço não precisa receber tráfego HTTP público, crie um Private Service",
  "deploys.reason.image_not_found":
    "A imagem {image} não foi encontrada no registry: o repositório ou a tag não existe. Verifique a URL e a tag da imagem, ou faça deploy de um digest que exista",
  "deploys.reason.image_credential_refused":
    "{host} recusou a credencial de registro deste serviço para a imagem {image} (HTTP {status}). Verifique o usuário e o token da credencial, ou remova a credencial deste serviço para baixar uma imagem pública anonimamente",
  "deploys.reason.image_access_refused":
    "O registry recusou o acesso à imagem {image}. Se a imagem for privada, adicione uma credencial de registro para {host} a este serviço",
  "deploys.reason.image_source_credential_refused":
    "{host} recusou a credencial de registro da fonte de build deste serviço para a imagem {image} (HTTP {status}). Verifique o usuário e o token da credencial, ou remova a credencial da fonte de build para baixar uma imagem pública anonimamente",
  "deploys.reason.image_source_access_refused":
    "O registry recusou o acesso à imagem {image}. Se a imagem for privada, adicione uma credencial de registro para {host} à fonte de build deste serviço",
  "deploys.reason.image_read_refused":
    "O registry recusou a leitura da imagem {image} (HTTP {status}). Verifique a URL e a tag da imagem",
  "deploys.reason.image_registry_unreachable":
    "O registry {host} não respondeu à leitura da imagem {image} por {minutes} minutos. Aguarde e faça o deploy novamente, ou verifique a página de status do provedor do registry",
  "deploys.reason.image_registry_unavailable":
    "O registry {host} está indisponível e não conseguiu servir a imagem {image}. Aguarde e faça o deploy novamente, ou verifique a página de status do provedor do registry",
  "deploys.reason.image_registry_rate_limited":
    "O registry {host} limitou o pull da imagem {image} pelo limite de requisições (HTTP 429). Aguarde o limite ser redefinido, use uma credencial de registry de uma conta com limite maior ou espelhe a imagem em outro registry",
  "deploys.reason.image_pull_internal_retrying":
    "Não foi possível fazer o pull da imagem {image} por um erro interno do sistema, não por um problema no seu código ou nas suas configurações. O pull é tentado novamente",
  "deploys.reason.image_pull_internal_failed":
    "Não foi possível fazer o pull da imagem {image} por um erro interno do sistema, não por um problema no seu código ou nas suas configurações. Faça o deploy novamente para tentar outra vez",
  "deploys.reason.image_too_large":
    "A imagem {image} tem {size} GB compactada, acima do limite de 10 GB para o tamanho compactado de uma imagem. Reduza o tamanho da imagem, por exemplo com um build multiestágio ou uma imagem base menor, e faça o deploy novamente",
  "deploys.reason.image_platform_unsupported":
    "A imagem {image} não foi compilada para {platform}, a plataforma em que os serviços são executados. Compile-a para essa plataforma, por exemplo com docker build --platform {platform}, envie-a e faça o deploy novamente",
  "deploys.reason.image_unreadable":
    "Não foi possível ler a imagem {image}: {cause}. Verifique a imagem e o registry dela, envie a imagem novamente se ela estiver danificada e faça o deploy novamente",
  "deploys.reason.image_user_unknown":
    "A imagem {image} configura o usuário {user}, que não pôde ser encontrado em /etc/passwd nem em /etc/group da imagem. Defina USER como um uid:gid numérico ou um usuário definido na imagem e faça o deploy novamente",
  "deploys.reason.image_unavailable_serving":
    "{cause}. As instâncias em execução não são afetadas, mas qualquer ação que faça o pull da imagem novamente, como um reinício ou um aumento de escala, falhará até que a imagem esteja acessível de novo",
  "deploys.reason.build_timed_out":
    "O build não terminou dentro da janela de build; verifique os logs de build",
  "deploys.reason.build_out_of_memory":
    "A memória se esgotou (mais de {memory} em uso) ao compilar seu código. Reduza a memória que seu build usa: tire dele o trabalho de que não precisa, como a verificação de tipos, ou limite o heap de um build Node.js com NODE_OPTIONS=--max-old-space-size",
  "deploys.reason.pre_deploy_timed_out":
    "O comando de pré-deploy não terminou dentro da janela; verifique os logs de pré-deploy",
  "deploys.reason.health_timed_out":
    "O deploy não ficou saudável dentro da janela do health gate; verifique os logs do serviço",
  "deploys.reason.startup_out_of_memory":
    "A instância ficou sem memória durante a inicialização (limite de {memory} no plano de computação; código de saída {code}) — reduza o uso de memória ou escolha um plano de computação maior",
  "deploys.reason.startup_crash_restarting":
    "O contêiner encerrou logo após iniciar e está reiniciando repetidamente (último código de saída {code}) — verifique os logs do serviço para ver a saída da falha.{hint}",
  "deploys.reason.startup_crash_stopped":
    "O contêiner encerrou logo após iniciar e sua instância parou (último código de saída {code}) — verifique os logs do serviço para ver a saída da falha.{hint}",
  "deploys.reason.startup_early_exit_restarting":
    'O contêiner encerrou logo após iniciar e está reiniciando repetidamente (último código de saída 0): o processo encerrou "com sucesso", mas cedo demais. Um serviço roda continuamente e não deve encerrar até receber SIGTERM; use um Cron Job para uma tarefa que termina quando seu trabalho acaba. Verifique nos logs do serviço por que ele encerrou.{hint}',
  "deploys.reason.startup_early_exit_stopped":
    'O contêiner encerrou logo após iniciar e sua instância parou (último código de saída 0): o processo encerrou "com sucesso", mas cedo demais. Um serviço roda continuamente e não deve encerrar até receber SIGTERM; use um Cron Job para uma tarefa que termina quando seu trabalho acaba. Verifique nos logs do serviço por que ele encerrou.{hint}',
  "deploys.reason.start_program_missing":
    'O contêiner não pôde iniciar: o programa de inicialização "{program}" não existe nesta imagem. O programa nunca rodou, então não há saída da aplicação nos logs. Verifique o comando do Docker e o entrypoint da imagem.',
  "deploys.reason.start_program_not_executable":
    'O contêiner não pôde iniciar: o programa de inicialização "{program}" não é executável nesta imagem. O programa nunca rodou, então não há saída da aplicação nos logs. Verifique o comando do Docker e o entrypoint da imagem.',
  "deploys.reason.start_program_not_executed":
    'O contêiner não pôde iniciar: o runtime de contêineres não conseguiu executar o programa de inicialização "{program}". O programa nunca rodou, então não há saída da aplicação nos logs. Verifique o comando do Docker e o entrypoint da imagem.',
  "deploys.reason.start_shell_missing":
    'O contêiner não pôde iniciar: o programa de inicialização "{program}" não existe nesta imagem. O programa nunca rodou, então não há saída da aplicação nos logs. Um comando do Docker roda por meio de {program} -c: remova o comando do Docker para usar o programa padrão da imagem ou use uma imagem que inclua {program}.',
  "deploys.reason.start_shell_not_executable":
    'O contêiner não pôde iniciar: o programa de inicialização "{program}" não é executável nesta imagem. O programa nunca rodou, então não há saída da aplicação nos logs. Um comando do Docker roda por meio de {program} -c: remova o comando do Docker para usar o programa padrão da imagem ou use uma imagem que inclua {program}.',
  "deploys.reason.start_shell_not_executed":
    'O contêiner não pôde iniciar: o runtime de contêineres não conseguiu executar o programa de inicialização "{program}". O programa nunca rodou, então não há saída da aplicação nos logs. Um comando do Docker roda por meio de {program} -c: remova o comando do Docker para usar o programa padrão da imagem ou use uma imagem que inclua {program}.',
  "deploys.reason.start_environment_too_large":
    'O contêiner não pôde iniciar: o ambiente é grande demais para iniciar "{program}": uma variável pode ter no máximo 128 KiB e o ambiente inteiro, cerca de 2 MiB. O programa nunca rodou, então não há saída da aplicação nos logs. Mova os valores grandes para arquivos secretos ou desvincule um grupo de ambiente.',
  "deploys.reason.start_could_not_launch":
    "O contêiner não pôde iniciar: o runtime de contêineres não conseguiu iniciar o programa de inicialização. O programa nunca rodou, então não há saída da aplicação nos logs. Verifique o comando do Docker e o entrypoint da imagem.",
  "deploys.reason.probe_http_waiting":
    "O contêiner está em execução, mas o health check {kind} ainda não teve sucesso, então o rollout está aguardando: GET {path} na porta {port}. Verifique se o caminho retorna um status 2xx ou 3xx na porta do próprio serviço.{hint}",
  "deploys.reason.probe_http_waiting_restarted":
    "O contêiner está em execução, mas o health check {kind} ainda não teve sucesso, então o rollout está aguardando: GET {path} na porta {port}. O health check de liveness já reiniciou o contêiner {restarts} vez(es), então a verificação está falhando, e não apenas lenta. Verifique se o caminho retorna um status 2xx ou 3xx na porta do próprio serviço.{hint}",
  "deploys.reason.probe_http_failed":
    "O contêiner está em execução, mas o health check {kind} nunca teve sucesso dentro da janela de rollout, então o deploy falhou: GET {path} na porta {port}. Verifique se o caminho retorna um status 2xx ou 3xx na porta do próprio serviço.{hint}",
  "deploys.reason.probe_http_failed_restarted":
    "O contêiner está em execução, mas o health check {kind} nunca teve sucesso dentro da janela de rollout, então o deploy falhou: GET {path} na porta {port}. O health check de liveness já reiniciou o contêiner {restarts} vez(es), então a verificação está falhando, e não apenas lenta. Verifique se o caminho retorna um status 2xx ou 3xx na porta do próprio serviço.{hint}",
  "deploys.reason.probe_tcp_waiting":
    "O contêiner está em execução, mas o health check {kind} ainda não teve sucesso, então o rollout está aguardando: uma conexão TCP com a porta {port}. Nenhum Health Check Path está definido, então a verificação é uma conexão TCP, que apenas pergunta se o processo está escutando nessa porta.{hint}",
  "deploys.reason.probe_tcp_waiting_restarted":
    "O contêiner está em execução, mas o health check {kind} ainda não teve sucesso, então o rollout está aguardando: uma conexão TCP com a porta {port}. O health check de liveness já reiniciou o contêiner {restarts} vez(es), então a verificação está falhando, e não apenas lenta. Nenhum Health Check Path está definido, então a verificação é uma conexão TCP, que apenas pergunta se o processo está escutando nessa porta.{hint}",
  "deploys.reason.probe_tcp_failed":
    "O contêiner está em execução, mas o health check {kind} nunca teve sucesso dentro da janela de rollout, então o deploy falhou: uma conexão TCP com a porta {port}. Nenhum Health Check Path está definido, então a verificação é uma conexão TCP, que apenas pergunta se o processo está escutando nessa porta.{hint}",
  "deploys.reason.probe_tcp_failed_restarted":
    "O contêiner está em execução, mas o health check {kind} nunca teve sucesso dentro da janela de rollout, então o deploy falhou: uma conexão TCP com a porta {port}. O health check de liveness já reiniciou o contêiner {restarts} vez(es), então a verificação está falhando, e não apenas lenta. Nenhum Health Check Path está definido, então a verificação é uma conexão TCP, que apenas pergunta se o processo está escutando nessa porta.{hint}",
  "deploys.reason.rollout_deadline_exceeded":
    "O rollout não ficou saudável dentro do prazo de progresso",
  "deploys.reason.pre_deploy_window_exceeded":
    "O comando de pré-deploy não terminou dentro da janela de {minutes} minutos; verifique os logs de pré-deploy",
  "deploys.reason.pre_deploy_out_of_memory":
    "O comando de pré-deploy ficou sem memória (código de saída {code}); verifique os logs de pré-deploy",
  "deploys.reason.pre_deploy_exited":
    "O comando de pré-deploy terminou com o código {code}; verifique os logs de pré-deploy",
  "deploys.reason.pre_deploy_failed":
    "O comando de pré-deploy falhou; verifique os logs de pré-deploy",
  "deploys.reason.pre_deploy_could_not_launch":
    "O comando de pré-deploy não pôde iniciar: o runtime de contêineres não conseguiu executar seu programa; o programa nunca rodou, então não há logs de pré-deploy",
  "deploys.reason.pre_deploy_program_missing":
    'O comando de pré-deploy não pôde iniciar: o programa "{program}" não existe nesta imagem; o programa nunca rodou, então não há logs de pré-deploy',
  "deploys.reason.pre_deploy_program_not_executable":
    'O comando de pré-deploy não pôde iniciar: o programa "{program}" não é executável nesta imagem; o programa nunca rodou, então não há logs de pré-deploy',
  "deploys.reason.pre_deploy_program_not_executed":
    'O comando de pré-deploy não pôde iniciar: o runtime de contêineres não conseguiu executar "{program}"; o programa nunca rodou, então não há logs de pré-deploy',
  "deploys.reason.build_never_started": "O build nunca iniciou: {cause}",
  "deploys.reason.build_abandoned":
    "O build não terminou dentro da janela de build, e o registro App deste serviço não pôde ser lido para explicar o motivo",
  "deploys.reason.deploy_abandoned":
    "O deploy não terminou dentro da janela, e o registro App deste serviço não pôde ser lido para explicar o motivo",
  "deploys.reason.platform_error":
    "O bex não pôde aplicar esta release por um erro da plataforma, não por um problema no seu código ou nas suas configurações. {support} informando a referência {ref}",
  "deploys.reason.canceled_suspended":
    "Cancelado quando o serviço foi suspenso",
  "deploys.reason.superseded_by_newer_release":
    "Substituído por uma release mais recente",
  "deploys.reason.superseded_by": "Substituído por {deploy}",
  "deploys.reason.canceled_by_restart":
    "Cancelado pelo reinício {deploy}, que manteve a release em execução: o que este deploy estava aplicando não foi implantado",
  "deploys.reason.canceled_along_with": "Cancelado junto com {deploy}",
  "deploys.reason.canceled_along_with_newer":
    "Cancelado junto com um deploy mais recente",
  "deploys.reason.restart_service_gone": "O serviço não existe mais",
  "deploys.reason.restart_wait_timed_out":
    "O deploy que este reinício aguardava não terminou em {wait}",
  "deploys.reason.deploy_wait_timed_out":
    "O deploy que este aguardava não terminou em {wait}",
  "deploys.reason.probe_other_waiting":
    "O contêiner está em execução, mas o health check {kind} ainda não teve sucesso, então o rollout está aguardando: o health check configurado. Verifique se o caminho retorna um status 2xx ou 3xx na porta do próprio serviço.{hint}",
  "deploys.reason.probe_other_waiting_restarted":
    "O contêiner está em execução, mas o health check {kind} ainda não teve sucesso, então o rollout está aguardando: o health check configurado. O health check de liveness já reiniciou o contêiner {restarts} vez(es), então a verificação está falhando, e não apenas lenta. Verifique se o caminho retorna um status 2xx ou 3xx na porta do próprio serviço.{hint}",
  "deploys.reason.probe_other_failed":
    "O contêiner está em execução, mas o health check {kind} nunca teve sucesso dentro da janela de rollout, então o deploy falhou: o health check configurado. Verifique se o caminho retorna um status 2xx ou 3xx na porta do próprio serviço.{hint}",
  "deploys.reason.probe_other_failed_restarted":
    "O contêiner está em execução, mas o health check {kind} nunca teve sucesso dentro da janela de rollout, então o deploy falhou: o health check configurado. O health check de liveness já reiniciou o contêiner {restarts} vez(es), então a verificação está falhando, e não apenas lenta. Verifique se o caminho retorna um status 2xx ou 3xx na porta do próprio serviço.{hint}",
  "deploys.reason.probe_open_port_waiting":
    "O contêiner está em execução, mas o health check {kind} ainda não teve sucesso, então o rollout está aguardando: uma conexão TCP com qualquer porta aberta da instância. Nenhum Health Check Path está definido, então a verificação é uma conexão TCP, que apenas pergunta se o processo está escutando em pelo menos uma porta.{hint}",
  "deploys.reason.probe_open_port_waiting_restarted":
    "O contêiner está em execução, mas o health check {kind} ainda não teve sucesso, então o rollout está aguardando: uma conexão TCP com qualquer porta aberta da instância. O health check de liveness já reiniciou o contêiner {restarts} vez(es), então a verificação está falhando, e não apenas lenta. Nenhum Health Check Path está definido, então a verificação é uma conexão TCP, que apenas pergunta se o processo está escutando em pelo menos uma porta.{hint}",
  "deploys.reason.probe_open_port_failed":
    "O contêiner está em execução, mas o health check {kind} nunca teve sucesso dentro da janela de rollout, então o deploy falhou: uma conexão TCP com qualquer porta aberta da instância. Nenhum Health Check Path está definido, então a verificação é uma conexão TCP, que apenas pergunta se o processo está escutando em pelo menos uma porta.{hint}",
  "deploys.reason.probe_open_port_failed_restarted":
    "O contêiner está em execução, mas o health check {kind} nunca teve sucesso dentro da janela de rollout, então o deploy falhou: uma conexão TCP com qualquer porta aberta da instância. O health check de liveness já reiniciou o contêiner {restarts} vez(es), então a verificação está falhando, e não apenas lenta. Nenhum Health Check Path está definido, então a verificação é uma conexão TCP, que apenas pergunta se o processo está escutando em pelo menos uma porta.{hint}",
  "deploys.reason.hint_image_default_port":
    " Nada aceitou uma conexão TCP na porta {port}, o padrão porque a imagem não declara portas TCP. O servidor deve escutar o host 0.0.0.0 na porta de PORT ({port}).",
  "deploys.reason.hint_image_declared_ports":
    " Nada aceitou uma conexão TCP na porta {port}, a porta principal escolhida entre as portas TCP declaradas pela imagem ({ports}). Faça o servidor escutar 0.0.0.0 em uma dessas portas, ou defina a variável de ambiente PORT como a porta em que ele escuta.",
  "deploys.reason.hint_web_image_declared_ports":
    " Nada aceitou uma conexão TCP na porta {port}, a porta principal escolhida entre as portas TCP declaradas pela imagem ({ports}). O servidor deve escutar o host 0.0.0.0 na porta de PORT ({env}) ou em uma das portas declaradas pela imagem.",
  "deploys.reason.hint_env_port_only":
    " Nada aceitou uma conexão TCP na porta {port}, definida pela variável de ambiente PORT do serviço; a imagem não declara nenhuma outra porta TCP. Faça o servidor escutar 0.0.0.0 na porta {port}, ou defina a variável de ambiente PORT como a porta em que ele escuta.",
  "deploys.reason.hint_env_port_closed":
    " Nada aceitou uma conexão TCP na porta {port}, definida pela variável de ambiente PORT do serviço. Vincule o servidor a 0.0.0.0 na porta {port} ou altere a variável de ambiente PORT para a porta em que ele escuta.",
  "deploys.reason.hint_last_result": " Último resultado: {result}.",
  "deploys.reason.hint_configured_port_only":
    " Nada aceitou uma conexão TCP na porta {port}, definida pela porta configurada do serviço; a imagem não declara nenhuma outra porta TCP. Faça o servidor escutar 0.0.0.0 na porta {port}, ou defina a variável de ambiente PORT como a porta em que ele escuta.",
  "deploys.reason.hint_env_port_declared":
    " Nada aceitou uma conexão TCP na porta {port}, definida pela variável de ambiente PORT do serviço; a imagem declara portas TCP ({ports}). Altere a variável de ambiente PORT para a porta em que ele escuta, ou remova-a para usar a porta da imagem.",
  "deploys.reason.hint_configured_port_declared":
    " Nada aceitou uma conexão TCP na porta {port}, definida pela porta configurada do serviço; a imagem declara portas TCP ({ports}). Defina a variável de ambiente PORT como a porta em que ele escuta.",
  "deploys.reason.hint_background_worker":
    " Se o serviço não precisa receber tráfego em nenhuma porta, crie um Background Worker.",
  "deploys.reason.hint_no_http_discovered":
    " Nenhuma porta respondeu HTTP durante a descoberta na inicialização.",
  "deploys.reason.hint_listening":
    " O processo está escutando na porta {port}.",
  "deploys.reason.hint_listening_adopted":
    " O processo está escutando na porta {port}, que o serviço agora usa.",
  "deploys.reason.hint_listening_ports":
    " O processo está escutando nas portas {ports}, e não na porta {port}; defina a variável de ambiente PORT como a que atende HTTP.",
  "deploys.reason.hint_listening_primary":
    " O processo está escutando na porta {port}, que o serviço agora usa como porta principal.",
  "deploys.reason.hint_no_open_port":
    " Nenhuma porta aberta foi detectada na instância: o servidor deve escutar o host 0.0.0.0 na porta de PORT ({port}).",
  "deploys.reason.hint_no_open_port_before":
    " Nenhuma porta aberta foi detectada na instância: o servidor deve escutar o host 0.0.0.0 na porta de PORT ({port}); antes ele escutava na porta {previous}.",
  "deploys.reason.hint_no_open_service_port":
    " Nenhuma porta aberta foi detectada na instância: o servidor deve escutar o host 0.0.0.0 na porta do serviço ({port}).",
  "deploys.reason.hint_no_open_port_localhost":
    " Nenhuma porta aberta foi detectada em 0.0.0.0, mas há portas abertas em localhost ({ports}): o servidor deve escutar o host 0.0.0.0 na porta de PORT ({port}).",
  "deploys.reason.hint_no_open_http_port":
    " Há portas abertas em 0.0.0.0 ({ports}), mas nenhuma responde HTTP: o servidor deve servir HTTP na porta de PORT ({port}). Se o serviço não precisa receber tráfego HTTP público, crie um Private Service.",
  "deploys.reason.hint_reserved_port":
    " O processo serve HTTP na porta {reserved}, que é reservada: vincule o servidor a 0.0.0.0 na porta de PORT ({port}). As portas reservadas são 18012, 18013 e 19099.",
  "deploys.reason.hint_crash_port_bind":
    " Se a falha for de vinculação de porta: o processo deve escutar em $PORT ({port}).",
  "deploys.reason.hint_early_exit_port":
    " O servidor deve continuar escutando em $PORT ({port}) até receber SIGTERM.",
  "deploys.reason.queued_build_limit":
    "{noun} tem {active}/{limit} builds simultâneos ativos; aguardando uma vaga",
  "deploys.reason.queued_cluster_full":
    "A capacidade de build do cluster está esgotada; aguardando uma vaga",
  "deploys.reason.queued_slot_taken":
    "Um despacho simultâneo ocupou a última vaga de build; aguardando uma vaga",
  "deploys.reason.queued_database":
    "Aguardando o banco de dados vinculado {database} ficar disponível antes do build",
  "deploys.reason.queued_key_value":
    "Aguardando o Key Value vinculado {keyvalue} ficar disponível antes do build",
  "deploys.reason.queued_service":
    "Aguardando o serviço vinculado {service} entrar no ar antes do build",
  "deploys.reason.queued_datastore":
    "Aguardando os detalhes de conexão de um datastore vinculado antes do build",
  "deploys.reason.waiting_database":
    "Aguardando o banco de dados vinculado {database} ficar disponível",
  "deploys.reason.waiting_key_value":
    "Aguardando o Key Value vinculado {keyvalue} ficar disponível",
  "deploys.reason.waiting_service":
    "Aguardando o serviço vinculado {service} entrar no ar",
  "deploys.reason.queued_build_credential":
    "Aguardando o registry aceitar a credencial de build deste app",
  "deploys.reason.queued_pull_credential":
    "Aguardando o registry aceitar a credencial de pull deste app",
  "deploys.reason.queued_capacity": "Aguardando capacidade de build: {detail}",
  "deploys.reason.queued_capacity_pod":
    "Aguardando capacidade de build: job de build despachado; aguardando a criação do pod de build",
  "deploys.reason.queued_capacity_no_node":
    "Aguardando capacidade de build: nenhum nó de build tem espaço para ele ainda",
  "deploys.reason.queued_capacity_short":
    "Aguardando capacidade de build: nenhum nó de build tem espaço para ele ainda (sem {resources} livre suficiente)",
  "deploys.reasonParam.kind.startup": "de inicialização",
  "deploys.reasonParam.kind.readiness": "de prontidão",
  "deploys.reasonParam.noun.workspace": "o workspace",
  "deploys.reasonWait.duration": "{units}",
  "deploys.reasonWait.hours": "{hours} h",
  "deploys.reasonWait.minutes": "{minutes} min",
  "deploys.reasonWait.seconds": "{seconds} s",
  "deploys.factBuild": "Compilação",
  "deploys.factBuildSource": "Origem de build",
  "deploys.buildIdLabel": "ID do build",
  "deploys.buildIdCopied": "ID do build copiado",
  "deploys.buildIdCopyFailed": "Não foi possível copiar o ID do build",
  "deploys.buildSourceIdLabel": "ID da origem de build",
  "deploys.buildSourceIdCopyFailed":
    "Não foi possível copiar o ID da origem de build",
  "deploys.noticesTitle": "Avisos",
  "deploys.noticeTroubleshoot":
    "Leia nossa {link} para ver formas comuns de resolver problemas no seu deploy.",
  "deploys.noticeTroubleshootLink": "documentação",
  "deploys.noticeRebuildSource":
    "O build deste deploy veio da origem de build {source}.",
  "deploys.noticeRebuildBody":
    "Refaça o build do último commit e implante-o neste serviço e nos demais serviços vinculados.",
  "deploys.noticeBuildCacheCleared": "Cache de build limpo",
  "deploys.noticeFreePlan": "Alterado para um plano de computação gratuito",
  "deploys.noticeMaintenance":
    "A bex executa periodicamente manutenções sem tempo de inatividade para garantir a confiabilidade da plataforma.",
  "deploys.noticeRolledBackTo": "Rollback para {deploy}",
  "deploys.noticeBuildGone":
    "O rollback não está disponível porque este build não existe mais.",
  "deploys.noticeSettingsGone":
    "O rollback não está disponível porque as variáveis de ambiente, os arquivos secretos e os comandos deste deploy não estão mais armazenados.",
  "deploys.noticeSyncedFrom": "Sincronizado de {blueprint}",
  "deploys.noticeCanceledByYou": "Cancelado por você",
  "deploys.noticeCanceledByYouViaApi": "Cancelado por você via API",
  "deploys.noticeCanceledBy": "Cancelado por {user}",
  "deploys.noticeCanceledByViaApi": "Cancelado por {user} via API",
  "deploys.noticeInProgress": "{deploy} está em andamento",
  "deploys.noticeAnotherDeploy": "Outro deploy",
  "deploys.noticeCancelPolicy":
    "Para evitar cancelar deploys ativos quando novos são acionados, ajuste sua {policy}",
  "deploys.noticeQueuePolicy":
    "Para evitar deploys na fila, ajuste sua {policy}",
  "deploys.noticePolicyLink": "política de deploys sobrepostos.",
  "deploys.noticeHealthWaiting":
    "Aguardando a {link} interna retornar um código de resposta de sucesso",
  "deploys.noticeHealthWaitingAt":
    "Aguardando a {link} interna retornar um código de resposta de sucesso em: {address}",
  "deploys.noticeHealthTimedOut":
    "Tempo esgotado aguardando a {link} interna retornar um código de resposta de sucesso",
  "deploys.noticeHealthTimedOutAt":
    "Tempo esgotado aguardando a {link} interna retornar um código de resposta de sucesso em: {address}",
  "deploys.noticeHealthLink": "verificação de integridade",
  "deploys.reservedPortWarning":
    "Parece que seu serviço pode estar escutando na porta {port}, que é uma porta reservada para {link} Configure seu serviço para escutar em uma porta que não esteja entre nossas portas reservadas: {ports}.",
  "deploys.reservedPortWarningLink": "planos de computação gratuitos.",
  "deploys.rollbackTitle": "Confirmar rollback",
  "deploys.rollbackLead":
    "O rollback reverte determinadas alterações de configuração.",
  "deploys.rollbackLearnMore": "Saiba mais.",
  "deploys.rollbackLoading": "Carregando as alterações de configuração",
  "deploys.rollbackUnavailable":
    "Não foi possível carregar a configuração do deploy que está no ar. Fazer rollback para este deploy pode causar alterações de configuração inesperadas.",
  "deploys.rollbackNoChanges":
    "Nenhuma alteração de configuração desde este deploy.",
  "deploys.rollbackRowStartCommand": "Comando de início",
  "deploys.rollbackRowPreDeployCommand": "Comando de pré-deploy",
  "deploys.rollbackRowDockerCommand": "Comando do Docker",
  "deploys.rollbackRowHealthCheckPath": "Caminho do health check",
  "deploys.rollbackRowInstances": "Instâncias",
  "deploys.rollbackRowEnvVars": "Variáveis de ambiente",
  "deploys.rollbackRowEnvGroup": "Grupo de ambiente",
  "deploys.rollbackRowSecretFiles": "Arquivos secretos",
  "deploys.rollbackRowPlan": "Plano",
  "deploys.rollbackNone": "nenhum",
  "deploys.rollbackChange": "Alteração de configuração",
  "deploys.rollbackRemoved": "Removido",
  "deploys.rollbackAdded": "Adicionado",
  "deploys.rollbackEnvKey": "Chave",
  "deploys.rollbackEnvValue": "Valor",
  "deploys.rollbackSecretFileAdded":
    "O arquivo secreto {name} foi adicionado após este deploy. O rollback o ignorará.",
  "deploys.rollbackSecretFileDeleted":
    "O arquivo secreto {name} foi excluído após este deploy. O rollback restaurará o arquivo.",
  "deploys.rollbackSecretFileChanged":
    "O arquivo secreto {name} foi alterado após este deploy. O rollback restaurará o conteúdo original.",
  "deploys.rollbackGroupUnlink":
    "O rollback desvinculará o grupo de ambiente {name}, que foi vinculado ao serviço após este deploy.",
  "deploys.rollbackGroupLink":
    "O rollback vinculará o grupo de ambiente {name}, que foi desvinculado do serviço após este deploy.",
  "deploys.rollbackGroupDeleted_one":
    "Este deploy estava vinculado a {n} grupo de ambiente que foi excluído desde então. Ele não pode ser restaurado.",
  "deploys.rollbackGroupDeleted_many":
    "Este deploy estava vinculado a {n} de grupos de ambiente que foram excluídos desde então. Eles não podem ser restaurados.",
  "deploys.rollbackGroupDeleted_other":
    "Este deploy estava vinculado a {n} grupos de ambiente que foram excluídos desde então. Eles não podem ser restaurados.",
  "deploys.rollbackGroupCurrentValues":
    "O rollback usará as chaves e os valores atuais dos grupos de ambiente vinculados a este deploy.",
  "deploys.rollbackStaticGroupNotUse":
    "O rollback não usará o grupo de ambiente {name}, que foi vinculado ao site após este build.",
  "deploys.rollbackStaticGroupUse":
    "O rollback usará o grupo de ambiente {name}, que foi desvinculado do site após este build.",
  "deploys.rollbackStaticGroupDeleted_one":
    "Este build usou {n} grupo de ambiente que foi excluído desde então. O rollback usará os valores originais dele.",
  "deploys.rollbackStaticGroupDeleted_many":
    "Este build usou {n} de grupos de ambiente que foram excluídos desde então. O rollback usará os valores originais deles.",
  "deploys.rollbackStaticGroupDeleted_other":
    "Este build usou {n} grupos de ambiente que foram excluídos desde então. O rollback usará os valores originais deles.",
  "deploys.rollbackStaticGroupOriginalValues":
    "O rollback usará os valores originais dos grupos de ambiente usados por este build.",
  "deploys.rollbackPlanWarning":
    "Seu plano atual tem alocações de CPU e memória menores que as do plano usado originalmente neste deploy. Talvez seja necessário mudar para outro plano para que o rollback seja bem-sucedido.",
  "deploys.rollbackStaticNotice":
    "As alterações em {what} não serão revertidas.",
  "deploys.rollbackStaticNoticeWhat":
    "redirecionamentos, reescritas e cabeçalhos",
  "deploys.rollbackAutoDeployTitle": "Deploy automático",
  "deploys.rollbackAutoDeployBody":
    "Será desativado neste serviço para evitar deploys acidentais.",
  "deploys.rollbackConfirm": "Fazer rollback para este deploy",
  "deploys.rollbackCancel": "Cancelar",
  "deploys.rollbackErrorTitle": "Erro:",
};

export default ptDeploys;
