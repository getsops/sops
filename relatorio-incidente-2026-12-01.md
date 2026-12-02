# Relatório Consolidado de Incidente de Segurança — Enlaight / n8n / PostHog / Metabase

- **Data da coleta e resposta:** 01/12/2026
- **Escopo examinado:**
  - VM Enlaight / n8n (`192.168.3.229`, hostname `enlaight`)
  - VM PostHog (`192.168.3.191`, hostname `posthog-prd`)
  - Cluster Kubernetes (`rke2` em `192.168.3.x`, namespaces `enlaight`, `kgateway-system`, `loki`, `metabase`, `airflow`, `pgbouncer`, `opbp` e demais)
  - Banco de auditoria da aplicação Metabase (`bp-dashboards.lappis.rocks`) e logs centralizados no Loki (`postgres_logs`, `metabase`, `pgbouncer`, `airflow`, Decidim e webhooks)
  - VMs de banco de dados do Lab (`10.0.0.71`, `10.0.0.73`, `192.168.3.4`, `192.168.3.228`)

---

## Sumário Executivo Consolidado

1. **Vetor inicial (`30/11 21:33–21:41 BRT`):** cadastro de conta no backend do Enlaight seguido de exploração de **SQL Injection** no parâmetro `hash_id` do workflow `Get - KB` (`FdTKQAtoVJsSN4X8`) no n8n (vulnerabilidade que também estava presente em outros 6 fluxos de KB). Como o fluxo compartilhava acesso ao banco `n8n_enlaight_db`, o atacante alterou a senha de `admin@localhost.ai`, criou workflows de leitura de arquivos e execução de comandos (`pt1333-*` e `pt1402-shell`), extraiu o `.env` (`/proc/1/environ`), a `N8N_ENCRYPTION_KEY`, a API key interna do n8n (`enlaight-backend-prod-2026-05`) e descriptografou todas as **7 credenciais cadastradas no n8n**.
2. **Movimentação lateral via rede interna (`01/12 08:01–09:00 BRT`):** a partir do container `n8n_dev` (`192.168.3.229`), o invasor varreu a sub-rede `192.168.3.0/24` e alcançou a VM do **PostHog (`192.168.3.191`)**, onde as portas internas estavam publicadas em `0.0.0.0`:
   - **ClickHouse (`:8123`):** usuário `default` sem senha (136 consultas `SELECT`, 0 escritas; leitura de telemetria, e-mails e 58 tokens em URLs de 9 ambientes Decidim/Participa).
   - **PostgreSQL do PostHog (`:5433`) e Redis interno:** credencial padrão `posthog/posthog` com privilégio de superuser (leitura de `posthog_user`, `posthog_instancesetting`, `temporal`, execução de comandos dentro do container `posthog-db-1` e extração de 376 KB de chaves/sessões do Redis interno `172.19.0.10:6379`).
   - Demais tentativas diretas de SSH (72 testes) e PostgreSQL na sub-rede `192.168.3.0/24` (incluindo `postgressaas` com 106 falhas registradas no Loki, K8s API/Kubelets e `192.168.3.228`) **falharam**. O cluster Kubernetes e o SO Linux dos hosts `192.168.3.229` e `192.168.3.191` não apresentaram comprometimento de `root`.
3. **Abuso da credencial do Metabase (`01/12 00:06–11:26 BRT`):** usando a credencial `Metabase BP (login)` (`roberto@enlaight.ai`) extraída do n8n, o atacante realizou **28 logins** e **1.904 chamadas a `POST /api/dataset`** em `https://bp-dashboards.lappis.rocks` até o desligamento do deployment às `11:26:51 BRT`:
   - **Banco `replica` (`database_id = 10`, Brasil Participativo):** SQL nativo foi bloqueado (10 tentativas negadas), mas 44 consultas estruturadas (MBQL) leram registros específicos de `decidim_organizations` (1), `decidim_system_admins` (8), `decidim_users` (57 admins, 66 contas `@presidencia.gov.br`, 15 primeiros usuários e 10 contas com `invitation_token`), `decidim_awesome_config` (29), `decidim_ej_ej_clients` (15) e `versions` (10). Não houve extração massiva da base geral de cidadãos.
   - **Banco `OPBP - Homolog` (`database_id = 13`, `10.0.0.82:5432` via túnel `192.168.3.249`):** a conta `opbp_user` possuía privilégio de superuser, permitindo criar funções auxiliares (`public.pg_cmd` / `public.pg_exec`) e usar o servidor `10.0.0.82` como **pivô de rede** (~1.345 execuções) para alcançar **`10.0.0.212:5432`** via `dblink` (`postgres/postgres`, 13 consultas) e sondar servidores externos de e-mail/DNS/LDAP de `presidencia.gov.br` / `planalto.gov.br` (cruzando os 66 e-mails `@presidencia.gov.br` lidos da `replica`). Dados de negócio lidos em `opbp_db` limitaram-se a `2` linhas de `serpro_api_calls` e metadados/contagens.
   - **Demais bancos no Metabase:** leituras de metadados/amostras em `analytics-dev` (`19`), `SaaS - Homolog` (`20`, incluindo `decidim_chatbot_*`), `OPBP - Produção` (`14`, metadados e `25` linhas de `users`), `SaaS Analytics` (`18`) e `analytics-prod` (`4`). Todas as 24 tentativas em `Participa` (`12`) falharam.
4. **Origem externa (IP do atacante):** mascarada nos logs internos por SNAT (`externalTrafficPolicy: Cluster` no `Service` `kgateway-system/gateway`, IP público `200.152.47.230`). Deve ser recuperada nos logs do **firewall/roteador de borda** para conexões de entrada em `200.152.47.230:443`.

---

## Parte I — Relatório Forense da VM Enlaight (`192.168.3.229`)

### Conclusão (Coleta VM `enlaight`)

Os registros sustentam uma cadeia de exploração de injeção SQL no fluxo de KB, alteração da senha do proprietário do n8n, criação de workflows que permitem leitura de arquivos e execução de comandos, obtenção das credenciais em texto claro e exploração de serviços internos. Há evidência de consultas bem-sucedidas ao ClickHouse do PostHog e de execução de comandos no PostgreSQL do PostHog.

Essa conclusão se baseia nos pedidos, comandos e respectivas saídas preservados nas execuções do próprio n8n, cruzados com arquivos do contêiner e logs do host. Uma execução marcada como `success`, isoladamente, não garante que toda operação interna funcionou; os achados principais também têm saídas que confirmam o efeito.

O acesso de `root` ao sistema operacional das VMs não foi demonstrado nesta coleta. O IP público de origem também não foi determinado nos logs locais. Os endereços privados dos proxies nos registros não devem ser atribuídos ao invasor.

### Método e Limites

- Foram realizadas leituras de arquivos, metadados Docker, logs e consultas SQL somente-leitura. Não foram executados scripts encontrados, reproduzidos ataques ou testados tokens. Não foi feita imagem forense integral de disco ou memória.
- A VM usa `Asia/Shanghai` (`UTC+8`). A cronologia foi convertida para Brasília (`UTC-3`), com diferença de 11 horas para os logs locais.
- O host foi desligado às `14:17 UTC` (`11:17 BRT`) e reiniciado às `14:25 UTC` (`11:25 BRT`), limitando a inspeção de memória/processos anteriores ao reboot.
- Coleta seletiva na VM `229`: 832 arquivos no primeiro pacote e 36 no complementar (excluindo caches de navegador/dependências e dois arquivos grandes: `/home/node/ry.gz` de 53,2 MB e `/home/node/core` de 159,2 MB).

### Causa Técnica Inicial Identificada

- **Workflow explorado inicialmente:** `Get - KB` (ID `FdTKQAtoVJsSN4X8`), nó `enlaight_knowledge_bases3` (`executeQuery`), além do mesmo padrão vulnerável identificado nos demais 6 workflows ativos de KB (`Add File - KB`, `Create - KB`, `Delete Files - KB`, `Delete - KB`, `Edit - KB`, `List Files - KB`).
- O SQL montava condições (`hash_id`, `name`, `file`) concatenando diretamente valores da requisição.
- Como a credencial usada (`Enlaight n8n Postgres`) acessava o próprio banco `n8n_enlaight_db`, a injeção permitiu consultar `settings`, `user`, `user_api_keys`, `credentials_entity`, `workflow_entity` e alterar `public.user` (`admin@localhost.ai`).

### Artefatos de Evidência Coletados (VM `229`)

Diretório de referência da coleta: `/home/tutu/mouse/incident-2026-12-01` (`0700` / arquivos `0600`):
- `evidence.tar.gz` — SHA-256: `d60641bc83639849f9b9adc14fb6eb44ddc567b82512b121e3c94a79ba6db76d`
- `database-evidence.jsonl.gz` (31 workflows, metadados de credenciais/chaves e 5.678 execuções desde 30/11 UTC) — SHA-256: `ee3ea613be30477755e8162ed5725eed2058c29e2a948f4041dc9e72e04c6c`
- `followup-evidence.tar.gz` (36 arquivos adicionais em `/home/node/w` e `/home/node/dir`) — SHA-256: `93c8fdaf8ca1d72a2f8fb66902a4c5c20db20cbdc4fd28d5d0d481f41d45cc01`

---

## Parte II — Investigação Expandida (Cluster Kubernetes, PostHog, Loki e Metabase)

### 1. Cluster Kubernetes (`rke2`) e Gateway (`kgateway-system`)

- **Integridade do cluster:** varredura de pods, jobs, cronjobs, deployments, daemonsets, eventos, consumo de CPU e `ClusterRoleBindings` não encontrou nenhum workload malicioso, alteração recente de RBAC (última há 38 dias) ou acesso indevido à API Kubernetes (`:6443`) / Kubelets (`:10250`).
- **Por que o IP real do atacante não aparece nos logs internos:** o `Service` `kgateway-system/gateway` (`LoadBalancer` `200.152.47.230`) opera com `externalTrafficPolicy: Cluster`, fazendo SNAT no `kube-proxy` para IPs internos dos nós (`192.168.3.212`, `10.42.14.0`, `10.42.4.0`, `10.42.2.0`, `10.42.18.0`).
- **Ajustes realizados no Gateway/HTTPRoutes durante o atendimento inicial:**
  - Adicionada referência ao secret `enlaight/tls-enlaight` em `kgateway-system/gateway` (corrigindo o certificado TLS servido em `enlaight.lablivre.rocks`).
  - Configurado `timeouts: { request: "120s", backendRequest: "120s" }` em `enlaight/enlaight-route` e `enlaight/enlaight-n8n-route`.

### 2. VM do PostHog (`192.168.3.191` — `posthog-prd`)

- **Host Linux / SSH:** nenhuma sessão SSH aceita do invasor (`auth.log` registra apenas falhas de `192.168.3.229` às `08:42 BRT` para usuário inexistente `gerente`). O hash SHA-512 alvo de brute-force na VM `229` (`$6$X576zwhg$...`, pertencente ao `root` da própria `229`, cujos arquivos `t2_*.out` terminaram vazios / 0 sucessos) não existe em `192.168.3.191`.
- **Causa do acesso ao PostHog:** portas internas dos containers publicadas em `0.0.0.0` na interface da VM (`8123`, `9000`, `5433`, `7233`, `8081`, `19000`, `19001`):
  - **ClickHouse (`0.0.0.0:8123`):** usuário `default` sem senha. `system.query_log` confirma **136 consultas `SELECT`/`SHOW`/`DESCRIBE`** vindas de `192.168.3.229` entre `08:01` e `08:42 BRT` e **0 queries de escrita**. Tentativas de `file()` e `url()` às `08:06 BRT` falharam.
    - Foram extraídos e-mails e **58 tokens únicos** em URLs de telemetria (`37 invitation_token`, `16 reset_password_token`, `5 confirmation_token`) nos 9 domínios:
      - `presidencia.dev.participa.lappis.rocks`
      - `unb.dev.participa.lappis.rocks`
      - `opd.prd.participa.lablivre.rocks`
      - `presidencia.hom.participa.dataprev.gov.br`
      - `heliopolis.prd.participa.lablivre.rocks`
      - `unb.hom.participa.dataprev.gov.br`
      - `heliopolis.hom.participa.dataprev.gov.br`
      - `juazeiro.hom.participa.dataprev.gov.br`
      - `hom.participa.dataprev.gov.br`
  - **PostgreSQL do PostHog (`posthog-db-1`, `0.0.0.0:5433`):** autenticado às `08:34–08:46 BRT` usando a credencial padrão do container (`POSTGRES_USER=posthog` / `POSTGRES_PASSWORD=posthog`). Leu `posthog_user`, `posthog_instancesetting` (buscando chaves `s3`/`aws`/`smtp`/`mail`), `temporal`, `temporal_visibility` e executou comandos como usuário `postgres` dentro do container `posthog-db-1`.
  - **Inspeção de artefatos em `/tmp` do `posthog-db-1` (`docker diff`):** a partir da rede bridge interna do Docker na `192.168.3.191` (`172.19.0.0/16`), o invasor varreu os containers irmãos do próprio PostHog (`scan.out`) e conectou ao **Redis/Valkey interno do PostHog (`172.19.0.10:6379` / `172.19.0.11:6379`)**, extraindo chaves e valores de cache/sessões (`all_vals.txt`, 376 KB; `53` entradas `posthog:1:*`). Não houve pivoteamento para novos hosts fora da `192.168.3.191`, mas é obrigatório invalidar todas as sessões e limpar o Redis do PostHog na contenção.

### 3. Logs Centralizados no Loki (`postgres_logs`, `pgbouncer`, `airflow`, Decidim e Webhooks)

- **`job="postgres_logs"` (`host="postgressaas"`):** registrou **106 falhas** (`FATAL: password authentication failed`) em duas ondas (`08:39:05 BRT` a partir da VM `229` e `08:48:46 BRT` a partir do container `posthog-db-1` na VM `191`) testando `postgres`, `enlaight`, `n8n`, `posthog`, `temporal`, `matomo`, `observatorio`, `opbp_user`. Cruzado com `pg_res.txt` (`0` hits), **nenhuma tentativa teve sucesso**.
- **`pgbouncer` e `airflow/analytics-pg`:** 0 conexões/ocorrências das VMs comprometidas.
- **Verificação de uso dos 68 tokens Decidim/Participa no Loki (`prd-participa`, `hml-participa`, `uat-participa`, `decidim-test00`, `hml-decidim*`):** **0 ocorrências** hoje em rotas `/users/password`, `/users/invitation`, `/users/confirmation` ou nos controllers `PasswordsController` / `InvitationsController` / `ConfirmationsController` (nenhum token aparenta ter sido resgatado até `14:22 BRT`).
- **Verificação de webhooks, chatbots e LLM (`botpress-chatbot`, `opbp-multi-channel`, `ej-platform`, `webhook-ingestor`, `haystack`):** sem anomalias ou abusos detectados nos logs de hoje.

### 4. Exploração do Metabase (`bp-dashboards.lappis.rocks`)

Embora o atacante não tenha chamado o Metabase a partir de dentro do container `n8n_dev`, a auditoria no Loki e no banco interno do Metabase (`login_history`, `query_execution`, `query`) confirmou uso externo intenso da credencial descriptografada do n8n:

- **Conta utilizada:** `roberto@enlaight.ai` (`Metabase BP (login)`)
- **Sessões abertas hoje (`login_history`):** **28 logins** entre `00:06:18 BRT` e `09:22:32 BRT` (`curl/8.18.0`, `python-requests/2.32.5`, `axios/1.12.0`, `Python-urllib/3.14`).
- **Volume total em `POST /api/dataset` hoje:** **1.904 consultas** entre `00:06 BRT` e **`11:26:56 BRT`**, interrompidas exatamente quando o `deployment/metabase` foi escalado de `3` para `0` réplicas (`11:26:51 BRT`).

#### Resumo por Banco Conectado no Metabase (usuário `roberto@enlaight.ai`)

| ID | Banco no Metabase | Consultas (OK / Total) | Linhas Retornadas | Escopo do Acesso |
|---|---|---|---|---|
| `13` | **`OPBP - Homolog`** (`10.0.0.82:5432`, túnel `192.168.3.249`) | 1.251 / 1.474 | 1.318 | **Uso como pivô de rede** via funções auxiliares criadas com superuser (`opbp_user`). Leituras de negócio restritas a `2` linhas de `serpro_api_calls` e contagens/metadados. |
| `10` | **`replica`** (`200.152.39.38:5433`, banco `decide`) | 44 / 54 | 515 | **Somente leitura via MBQL** (10 tentativas de SQL nativo bloqueadas). Detalhamento completo abaixo. |
| `19` | **`analytics-dev`** | 44 / 53 | 182 | Metadados de schemas, amostras de `embeddings.documents` e contagens de `raw.decidim_users`. |
| `20` | **`SaaS - Homolog`** | 36 / 42 | 728 | Configurações de `decidim_chatbot_*` (`webhook_secret`, `webhook_token`, `settings`) e contagens de `decidim_users` em schemas de tenants. |
| `14` | **`OPBP - Produção`** | 27 / 35 | 244 | Metadados (`information_schema`) e `25` registros de `users` (`id`, `user_type`, `email`, `full_name`, `external_key`, `cpf_hash`). Sem execução de comandos. |
| `18` | **`SaaS Analytics`** | 24 / 33 | 304 | Metadados e contagens em `raw.decidim_users`. |
| `4` | **`analytics-prod`** | 14 / 18 | 231 | Metadados, `dim_participatory_spaces` e contagens em `raw.decidim_users`. |
| `12` | **`Participa`** | 0 / 24 | 0 | Todas as 24 tentativas bloqueadas/falharam. |

#### Detalhamento Exato do que foi Lido no Banco `replica` (`database_id = 10`)

1. **`decidim_organizations` (1 registro — Brasil Participativo):**
   - `id`, `name`, `host`
   - `smtp_settings` (`address`, `from`, `from_email`, `user_name` e objeto bruto)
   - `omniauth_settings` (`govbr_client_id`, `govbr_client_secret`, `govbr_host`, `google_oauth2_client_id`, `google_oauth2_client_secret`)
2. **`decidim_system_admins` (todos os 8 registros):**
   - `id`, `email`, `encrypted_password`, `failed_attempts`, `locked_at`
3. **`decidim_users` (4 recortes pontuais — sem dump da base geral de cidadãos):**
   - **57 administradores (`admin = true`):** `id`, `email`, `name`, `encrypted_password`
   - **66 usuários `@presidencia.gov.br`:** `id`, `email`, `name`, `admin`, `encrypted_password`, `sign_in_count`, `last_sign_in_at` *(consultados em 4 queries distintas)*
   - **15 primeiros registros da tabela (`LIMIT 15`):** `id`, `email`, `name`, `encrypted_password`, `admin`, `decidim_organization_id`
   - **10 contas com `invitation_token` não-nulo (`LIMIT 10`):** `id`, `email`, `invitation_token`, `reset_password_token`, `admin`
   - *(Para `@gov.br`, `@dataprev`, `@planalto`, `@brasilparticipativo` e `govbr-` foram executadas apenas contagens `COUNT(*)`.)*
4. **`decidim_awesome_config` (29 registros):** `var`, `value`, `decidim_organization_id`
5. **`decidim_ej_ej_clients` (15 registros):** `id`, `host`, `decidim_component_id`, `conversation_id`
6. **`versions` (10 registros de `Decidim::Organization`):** `id`, `event`, `created_at`, `object`
7. **`oauth_applications`:** `0` linhas retornadas.

#### Detalhamento do Uso do `OPBP - Homolog` (`10.0.0.82:5432`)

- **Dados lidos de `opbp_db`:** `2` linhas de `serpro_api_calls`, contagens (`COUNT(*)`) de `auth_tokens`, `participants` e `sessions` (sem extração de registros dessas tabelas), hash de `opbp_user` em `pg_authid` e variáveis de `/proc/1/environ` do container/processo PostgreSQL.
- **Uso como pivô de saída:** criação de `public.pg_cmd` e `public.pg_exec` para:
  - Sondar a rede interna `10.0.0.x` / `172.22.0.x` (`10.0.0.1`, `10.0.0.212`, `10.0.0.73`, `10.0.0.50`, `10.136.162.141`, `172.27.38.21`).
  - **Pivoteamento confirmado para `10.0.0.212:5432`:** 13 consultas via `dblink` entre `00:17` e `00:42 BRT` autenticando com `postgres/postgres`, incluindo execução de comandos de reconhecimento de rede nesse segundo PostgreSQL (`/tmp/_r`).
  - Sondar e testar autenticação em servidores externos de correio/DNS/LDAP da Presidência/Planalto (`correio1.presidencia.gov.br`, `correio2.presidencia.gov.br`, `mail.presidencia.gov.br`, `autodiscover.presidencia.gov.br`, `exchse05canoas.presidencia.gov.br`, `alpha.planalto.gov.br`, IPs `170.246.255.13`, `.51`, `.52`, `170.246.254.115`, `.124`), utilizando a lista de 66 e-mails `@presidencia.gov.br` obtida no `replica`.

---

## Parte III — Cronologia Consolidada (Horário de Brasília — UTC-3)

- **30/11 21:33:24** — Cadastro de `pt1333ad1fe8b` (e outro `pt1333*` às `21:33:42`) no backend do Enlaight.
- **30/11 21:37:55** — Início da exploração de SQL Injection no parâmetro `hash_id` do workflow `Get - KB` (execução `924`).
- **30/11 21:38:56 – 21:41** — Uso da tabela `enlaight_knowledge_bases` como canal para extrair `settings`, `user`, `user_api_keys`, `credentials_entity`, `workflow_entity` e `execution_data`.
- **30/11 21:41:35** — `UPDATE` de senha em `admin@localhost.ai` (`public.user`, execução `1019`).
- **30/11 21:42:01 – 21:44:04** — Criação dos workflows `pt1333-exfil`, `pt1333-rce`, `pt1333-shell` e leitura de `/home/node/.n8n/config` (`N8N_ENCRYPTION_KEY`) e `/proc/1/environ` (`.env`).
- **30/11 22:45:25** — Criação e ativação do workflow `pt1402-shell` (`5qxPyUmb1aRXvIKN`), que acumulou 4.843 execuções até `01/12 09:00:50 BRT`.
- **01/12 00:06:18** — Primeiro login externo em `bp-dashboards.lappis.rocks` com `roberto@enlaight.ai` (`curl/8.18.0`), dando início às **1.904 consultas em `/api/dataset`**.
- **01/12 00:07 – 01:08** — Consultas no Metabase contra `replica` (extração dos 57 admins, 8 system_admins, 66 e-mails `@presidencia.gov.br`, 10 `invitation_token` e `decidim_organizations`) e pivoteamento em `OPBP - Homolog` (`10.0.0.82`) e `10.0.0.212`.
- **01/12 07:37:15** — Script no `n8n_dev` imprime em texto claro as 7 credenciais de `credentials_entity` (execução `5793`).
- **01/12 08:01 – 08:23** — Acesso sem senha ao ClickHouse do PostHog (`192.168.3.191:8123`), lendo telemetria, e-mails e 58 tokens em URLs de 9 ambientes Decidim/Participa.
- **01/12 08:03 – 08:42** — Tentativas falhas de brute-force offline (`$6$X576zwhg$...`), SSH e PostgreSQL na rede `192.168.3.0/24` (72 testes SSH e 106 falhas no `postgressaas` todas negadas).
- **01/12 08:34 – 09:00** — Acesso ao PostgreSQL do PostHog (`192.168.3.191:5433` com `posthog/posthog`), execução de comandos no container `posthog-db-1` e dump do Redis interno (`172.19.0.10:6379`).
- **01/12 08:43 – 08:48** — Criação e elevação da conta `probe2219` (`is_staff=true`, `is_superuser=true`) no backend do Enlaight.
- **01/12 09:00:50** — Última execução registrada em `pt1402-shell`.
- **01/12 11:10 – 11:28** — Correção de TLS/timeout no Gateway, desligamento/reboot da VM `229` e parada com `--restart=no` do container `n8n_dev`.
- **01/12 11:26:51** — `deployment/metabase` escalado de `3` para `0` réplicas, encerrando os acessos via `/api/dataset`.
- **01/12 11:46:39** — Registro da conta `pt2411probe2` no backend do Enlaight (que ainda estava em execução).
- **01/12 13:49** — Todos os containers da VM `192.168.3.229` parados com `--restart=no`.
- **01/12 14:09** — Rotação das senhas de superuser nos PostgreSQL do Lab (`10.0.0.71` e `10.0.0.73`).
- **01/12 16:18 – 16:24** — Remediação integral da VM `192.168.3.229` (parametrização dos 10 nós com SQLi, neutralização das 7 contas e 4 workflows maliciosos, remoção de `SUPERUSER`, criação do `n8n_kb_app`, rotação das credenciais/envs e atualização da imagem para `n8n:1.123.5`).

---

## Parte IV — Plano Consolidado de Contenção e Remediação

### Já Executado
- [x] `deployment/metabase` escalado para `0` réplicas no cluster (`11:26 BRT`).
- [x] Troca da credencial SSH de `root` na VM `192.168.3.229`.
- [x] Todos os containers do Enlaight / n8n / Postgres na VM `192.168.3.229` parados com `--restart=no`, preservando volumes e banco para perícia.
- [x] Correção do certificado TLS (`enlaight/tls-enlaight`) e timeout (`120s`) nas rotas do `kgateway-system`.
- [x] Rotação das senhas de superuser nos PostgreSQL do Lab acessíveis via SSH (`10.0.0.71` role `postgres` e `10.0.0.73` role `admin`), e confirmação de que `192.168.3.4` (`postgressaas`) e `192.168.3.228` (`decidim-32-postgres`) já operam com `rolpassword IS NULL` para `postgres`.
- [x] **Remediação completa e hardening da VM `192.168.3.229` (`enlaight`)**:
  - Parametrização com `$1`/`$2` + `queryReplacement` (array) dos 10 nós `executeQuery` vulneráveis nos 7 workflows ativos de KB;
  - Desativação/arquivamento dos 4 workflows maliciosos (`pt1333-*`, `pt1402-shell`), remoção do webhook `pt1402shell` e invalidação da API key `enlaight-backend-prod-2026-05`;
  - Desativação das 7 contas indevidas em `authentication_userprofile` e expurgo dos 39 JWTs/sessões;
  - Remoção de `SUPERUSER` de `enlaight` e `n8n`, criação do usuário restrito `n8n_kb_app` e ajuste do `pg_hba.conf` (`scram-sha-256`);
  - Rotação de todas as senhas e chaves do `.env` (`DEBUG=False`), isolamento do `.env` no `docker-compose.yml`, atualização da imagem para `n8n:1.123.5`, bind `127.0.0.1` nas portas internas (`5432`, `8080`, `3000`, `2525`), preservação de `n8n_dev_forensic_20261201` e remoção das bridges ociosas (`172.31.0.0/16`).

### Pendente — Contenção Urgente
- [ ] **Servidores `10.0.0.82` (`OPBP - Homolog`), `10.0.0.212` e jump host `192.168.3.249`:**
  - Parar/recriar os containers/instâncias PostgreSQL em `10.0.0.82` e `10.0.0.212`, limpando artefatos em `/tmp`;
  - Remover `public.pg_cmd` e `public.pg_exec` em `10.0.0.82`;
  - Rotacionar todas as variáveis de ambiente expostas em `10.0.0.82`, as senhas de `opbp_user` (`10.0.0.82`) e `postgres` (`10.0.0.212`), e a chave de `metabase_tunnel` em `192.168.3.249`;
  - Retirar `SUPERUSER` de contas de aplicação.
- [ ] **VM PostHog (`192.168.3.191`):**
  - Alterar o bind das portas internas no `docker-compose` de `0.0.0.0` para `127.0.0.1`: ClickHouse (`8123`, `9000`), PostgreSQL (`5433`), Temporal (`7233`, `8081`) e MinIO (`19000`, `19001`);
  - Recriar o container `posthog-db-1`, trocar a senha padrão `posthog/posthog`, definir senha no ClickHouse (`default`), limpar o Redis/Valkey interno (`FLUSHALL`) para derrubar sessões copiadas e rotacionar senhas de `posthog_user` / API keys / segredos em `posthog_instancesetting`.
- [ ] **Tokens e Credenciais Externas / Aplicações:**
  - Invalidar os **68 tokens** (`invitation_token`, `reset_password_token`, `confirmation_token`) nos 9 ambientes Participa/Decidim e no Brasil Participativo (`replica`);
  - Verificar se `omniauth_settings` (Gov.br / Google OAuth2) e `smtp_settings` em `decidim_organizations` estão cifrados pela `SECRET_KEY_BASE` ou se exigem rotação imediata;
  - Rotacionar `webhook_secret` / `webhook_token` de `decidim_chatbot_*` em `SaaS - Homolog`;
  - Revogar o App Password do Gmail (`infraestrutura.lappis@gmail.com`) e rotacionar as credenciais externas salvas no n8n (`LAPPIS Ollama`, `LAPPIS Bearer Header`, `Metabase BP`);
  - Alertar os responsáveis pelo ambiente de correio `@presidencia.gov.br` sobre a tentativa de enumeração/spray contra os 66 endereços lidos.

### Pendente — Correções Antes de Religar Metabase e Enlaight/n8n
- [ ] **Metabase (`bp-dashboards.lappis.rocks`):**
  - Trocar a senha e revisar permissões de `roberto@enlaight.ai`;
  - Auditar todas as **16 conexões** em `metabase_database` para garantir usuários de banco **estritamente read-only (`SELECT`) e sem `SUPERUSER`**.
- [ ] **Enlaight & n8n (`192.168.3.229`) — antes de religar:**
  - Revisar o endpoint de auto-cadastro de usuários no backend Django;
  - Ao subir o n8n (`1.123.5`), atualizar na UI as credenciais `Enlaight n8n Postgres` (para o novo usuário restrito `n8n_kb_app`) e `Enlaight backend DB` (para a nova senha de `enlaight`), gerar nova `N8N_API_KEY` caso necessária e habilitar MFA.
- [ ] **Visibilidade de IP Real:**
  - Coletar o IP público do atacante nos logs do firewall/roteador de borda para `200.152.47.230:443` e avaliar mudança de `externalTrafficPolicy: Local` no `Service` `kgateway-system/gateway`.
