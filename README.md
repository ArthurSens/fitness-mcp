# fitness-mcp

Servidor MCP pessoal **inteiramente em Go**, com uma conexão e dois módulos:

- **Garmin:** leitura de saúde/atividades e escrita de treinos, agenda e medidas no Garmin Connect.
- **diet:** catálogo de alimentos, inventário de disponibilidade e diário de refeições em SQLite local, com cálculo de calorias, proteínas, carboidratos, lipídios saturados e insaturados, fibras e cinco micronutrientes opcionais: cálcio, vitamina B12, vitamina C, potássio e ferro, inclusive sem registrar consumo.

Um processo, um binário e uma imagem Docker. Ferramentas têm prefixos `garmin_` e `diet_`.
Não há gateway ou processo Python em execução. O pacote Meu Fitness inclui skills para
registrar, corrigir e repetir refeições, com resumo visual do dia quando há metas vigentes e catálogo versionado em
`.agents/plugins/marketplace.json`. Veja [marketplace, instalação e atualização](docs/plugin-marketplace.md).

Inclui também `fitness-recommend-recipes`, para escolher o que comer agora com
alimentos e utensílios disponíveis, fotos quando disponíveis e, com metas vigentes,
nutrientes calculados e gráficos do dia e de cada alternativa. Também sugere delivery explícito.

## Executar localmente

Requer Go 1.26.5+. Python 3 é usado pelo smoke test, importador TACO e
configurador de túnel no host. As skills também oferecem renderizadores opcionais
com Python/Matplotlib no cliente; o servidor e a imagem não executam Python.

```sh
make build
./bin/fitness-mcp doctor
./bin/fitness-mcp
```

O último comando aguarda MCP em stdin; stdout é reservado ao protocolo.
`diet` e o catálogo de exercícios funcionam sem autenticação Garmin ou internet.

Por padrão, os dados ficam em `os.UserConfigDir()/fitness-mcp/`
(`~/Library/Application Support/fitness-mcp/` no macOS).

| Variável | Uso |
| --- | --- |
| `FITNESS_DATA_DIR` | Diretório de dados; contém `diet.sqlite` e `garmin/` |
| `FITNESS_TIMEZONE` | Fuso IANA; padrão `America/Sao_Paulo` |
| `DIET_DB_PATH` | Sobrescreve o caminho do diário SQLite |
| `DIET_FOODS_FILE` | JSON adicional importado apenas na criação |
| `GARMIN_TOKEN_FILE` | Sobrescreve `garmin/tokens.json` |

Use caminhos absolutos. `.env` é carregado apenas quando informado:

```sh
./bin/fitness-mcp --env-file /caminho/fitness-mcp/.env doctor
```

Variáveis já exportadas têm prioridade. O exemplo `.env.example` não deve substituir uma configuração existente.

## Biblioteca Go de alimentação

Outros módulos Go podem importar `github.com/ArthurSens/fitness-mcp/diet`.
O comando local também usa esse pacote; regras, armazenamento e os 15 handlers
`diet_` continuam sendo a mesma implementação.

```go
diary, err := diet.New(ctx, diet.Config{
    DBPath:    "/caminho/de/desenvolvimento/diet.sqlite",
    Timezone:  "America/Sao_Paulo",
    FoodsFile: "", // JSON adicional opcional, como DIET_FOODS_FILE no CLI
})
if err != nil {
    return err
}
defer diary.Close()

server := mcp.NewServer(&mcp.Implementation{Name: "meu-consumidor", Version: "dev"}, nil)
diary.RegisterTools(server)
return server.Run(ctx, &mcp.StdioTransport{})
```

O exemplo é o corpo de uma função que recebe `ctx context.Context` e retorna
`error`, com imports de `github.com/ArthurSens/fitness-mcp/diet` e
`github.com/modelcontextprotocol/go-sdk/mcp`.

`DBPath` e `Timezone` são obrigatórios. O fuso segue `time.LoadLocation`; prefira
um nome IANA como no exemplo (`Local` usa o fuso do sistema, como no CLI).
A biblioteca não lê variáveis de configuração do CLI, não inicia telemetria, não
registra Garmin nem `connection_status` e não escolhe transporte ou identidade.
O consumidor mantém o diário aberto enquanto suas ferramentas estiverem em uso,
encerra o transporte e então chama `Close`. `Ping(ctx)`, `FoodCount(ctx)` e
`Timezone()` permitem implementar seu próprio status sem acessar tipos internos.
O registro deve ocorrer uma vez por servidor, antes de atender chamadas.

Todos os diários usam um catálogo privado no SQLite, inclusive no MCP local.
`Create(ctx, cfg)` reserva exclusivamente um arquivo novo e importa TACO e USDA (e o
JSON adicional opcional) na mesma transação do schema e dos metadados da carga.
`Open(ctx, cfg)` exige um arquivo existente com schema atual e carga concluída;
nunca cria banco, repõe alimentos ausentes ou importa novamente as referências.
`New` escolhe entre essas duas operações para a conveniência do CLI.

Buscas e cálculos leem somente os alimentos daquele banco; atualizações do executável não trocam a sua
edição das tabelas. Itens `taco:`, `usda:` e `custom:` podem ser corrigidos com versão atual.
`provenance` distingue valores informados pelo usuário da referência inicial,
cuja cópia completa é preservada no SQLite. Refeições salvas mantêm seus
nutrientes e versões, até uma substituição explícita dos seus itens.

Veja [armazenamento e recuperação do diário](docs/diet-storage.md).

Use a mesma versão compatível do SDK MCP do `go.mod`. A biblioteca permanece no
módulo existente, com o requisito de Go 1.26.5+. Consumidores podem fixar uma tag
ou pseudoversão desse módulo; esta implementação não cria tags automaticamente.
O pacote `diet` não importa Garmin nem a telemetria do CLI, embora
essas dependências continuem declaradas no módulo compartilhado.

## Telemetria OpenTelemetry

Tracing e métricas MCP são opcionais e desabilitados por padrão. Para exportar
via OTLP **HTTP/protobuf** a um Collector local:

```sh
FITNESS_OTEL_ENABLED=true \
OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4318 \
./bin/fitness-mcp serve
```

Também é possível passar essas variáveis no ambiente do processo pelo cliente MCP.
O endpoint geral recebe os sufixos `/v1/traces` e `/v1/metrics`. Os endpoints
específicos de cada sinal devem incluir o caminho completo.

| Variável | Uso |
| --- | --- |
| `FITNESS_OTEL_ENABLED` | Habilita exportação quando `true`; padrão `false` |
| `OTEL_SDK_DISABLED` | `true` desabilita exportação mesmo se habilitada acima |
| `OTEL_GO_X_OBSERVABILITY` | `true` habilita métricas experimentais do SDK/exportadores da versão Go fixada |
| `OTEL_SERVICE_NAME` | Nome do serviço; padrão `fitness-mcp` |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | URL base; padrão do SDK `http://localhost:4318` |
| `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT`, `OTEL_EXPORTER_OTLP_METRICS_ENDPOINT` | URLs completas; têm prioridade sobre o endpoint geral |
| `OTEL_EXPORTER_OTLP_HEADERS` | Headers de autenticação no formato `chave=valor,chave2=valor2`, com valores percent-encoded quando necessário |
| `OTEL_EXPORTER_OTLP_TRACES_HEADERS`, `OTEL_EXPORTER_OTLP_METRICS_HEADERS` | Headers específicos por sinal, substituindo os gerais |
| `OTEL_EXPORTER_OTLP_PROTOCOL` | Somente `http/protobuf`; também validado nas variantes `TRACES_PROTOCOL` e `METRICS_PROTOCOL` |
| `OTEL_EXPORTER_OTLP_TIMEOUT` | Timeout de exportação em milissegundos; variantes `TRACES_TIMEOUT` e `METRICS_TIMEOUT` têm prioridade |
| `OTEL_METRIC_EXPORT_INTERVAL` | Intervalo das métricas em milissegundos; padrão do SDK `60000` |
| `OTEL_TRACES_SAMPLER`, `OTEL_TRACES_SAMPLER_ARG` | Amostragem de traces segundo o SDK Go; padrão `parentbased_always_on` |

O servidor registra spans `SERVER` por operação e o histograma
`mcp.server.operation.duration` em segundos. Chamadas de ferramentas recebem
`mcp.method.name=tools/call`, `gen_ai.operation.name=execute_tool` e
`gen_ai.tool.name`. Erros de protocolo, timeouts, cancelamentos e resultados
`isError=true` são identificados sem exportar mensagens de erro. Resultados
parciais continuam inalterados; o middleware não interpreta o conteúdo retornado.

Não há captura de argumentos, resultados, refeições, tokens, URIs de recursos ou
mensagens de exceção, nem opção para habilitar captura de conteúdo. São usados
apenas metadados do protocolo. Nomes de ferramentas inexistentes e métodos
desconhecidos não viram labels arbitrários. `traceparent` e `tracestate` são
extraídos de `params._meta`; outros metadados e baggage não são exportados.
Sem contexto enviado pelo cliente, o servidor inicia um trace próprio.

A exportação ocorre em background, sem escrever em stdout. Falhas de exportação
produzem em stderr apenas `signal=metrics|traces|sdk` e uma categoria fixa em
`error_type` (timeout, DNS, conexão, TLS, EOF, rejeição ou outro), sem a mensagem
original, e não falham operações MCP. Com `OTEL_GO_X_OBSERVABILITY=true`, as
métricas `otel.sdk.*` identificam filas, exportadores, status HTTP e falhas; uma
view remove atributos de endpoint dessas métricas. Os nomes são experimentais
e acompanham a versão do SDK fixada no `go.mod`. Configuração
inválida detectada na inicialização gera aviso e mantém o servidor funcionando
sem telemetria. No encerramento, o flush tem limite total de cinco segundos.
Login, importação de sessão e `doctor` não inicializam exportação.

As [convenções MCP/GenAI usadas](https://github.com/open-telemetry/semantic-conventions-genai/blob/203e363943bd35b0f1d32cc9ba8bc17bb64b181d/docs/gen-ai/mcp.md)
estão em desenvolvimento; a revisão está fixada em `internal/telemetry/mcp.go`.

## Autenticar Garmin

```sh
./bin/fitness-mcp garmin login
./bin/fitness-mcp doctor --garmin
```

O login solicita email, senha oculta e MFA no terminal. Senha não é armazenada;
tokens renováveis ficam em arquivo privado. Não há ferramenta MCP de login.
`doctor` verifica apenas recursos locais; `doctor --garmin` também consulta o perfil
para verificar autenticação, exibindo somente estado. `connection_status` não faz essa consulta.
Uma sessão expirada não impede o módulo `diet` de funcionar.

Se o login retornar HTTP 429, não repita tentativas em sequência. Uma sessão DI
já autenticada pode ser importada explicitamente por stdin (formatos Python
`di_token`/`di_refresh_token`/`di_client_id` e Barnes são aceitos):

```sh
./bin/fitness-mcp garmin import-session --stdin < /caminho/privado/sessao.json
./bin/fitness-mcp doctor --garmin
```

A importação é offline, não imprime tokens e recusa sobrescrever uma sessão
existente. Antes de transferir uma sessão, pare o processo de origem que a renova:
dois processos com cópias do mesmo refresh token podem invalidar um ao outro.
O uso de uma sessão real existente exige autorização explícita do operador.

O cliente é `github.com/barnes-c/go-garminconnect` **v1.1.2**, API não oficial.
Autenticação, renovação e escritas usam a biblioteca. Leituras usam caminhos fixos
e o token do cliente, preservando JSON original e paginação sem perder campos dos
modelos tipados. Nenhuma ferramenta aceita URL ou endpoint arbitrário.

## Cliente MCP

```json
{
  "mcpServers": {
    "fitness": {
      "command": "/CAMINHO/fitness-mcp/bin/fitness-mcp"
    }
  }
}
```

O exemplo acima conecta diretamente ao binário por stdio, após `make build`.
O plugin distribuído pelo marketplace usa `plugin.json`, `.app.json` e `skills/`
para reunir as skills com o aplicativo Meu Fitness já conectado pelo túnel.
Ele não inicia outro binário nem distribui credenciais. Veja
[configuração e atualização do plugin](docs/plugin-marketplace.md).

## Docker

O workflow `Publish containers` publica no GHCR a cada push em `main` e também
pode ser executado manualmente. As duas variantes suportam `linux/amd64` e
`linux/arm64`, com tags imutáveis pelo SHA completo do commit:

- `ghcr.io/arthursens/fitness-mcp:<sha>`: MCP por stdio.
- `ghcr.io/arthursens/fitness-mcp-tunnel:<sha>`: MCP com túnel privado OpenAI.

Para verificar uma publicação, substitua `<sha>` pelo commit desejado:

```sh
docker buildx imagetools inspect ghcr.io/arthursens/fitness-mcp:<sha>
docker buildx imagetools inspect ghcr.io/arthursens/fitness-mcp-tunnel:<sha>
```

Para construir e executar localmente:

```sh
docker compose build
docker compose run --rm -T fitness doctor
docker compose run --rm -it fitness garmin login
docker compose run --rm -T fitness doctor --garmin
```

A imagem executa sem root, tem certificados CA e persiste dados no volume
`fitness-mcp_fitness_data`. Não remova esse volume para preservar diário e sessão.
Para execução MCP stdio pelo cliente, use `docker compose -f /CAMINHO/fitness-mcp/compose.yaml run --rm -T fitness`.
Não execute dois logins com a mesma sessão. O lock local serializa operações Garmin,
incluindo renovação de tokens e progresso de escritas, entre processos deste servidor.

### Conectar à OpenAI por túnel privado

O pacote Meu Fitness com skills, disponível em **Admin → Plugins** após a
[sincronização do marketplace](docs/plugin-marketplace.md),
é atualizado pelo GitHub e reutiliza o aplicativo Meu Fitness existente,
conectado por túnel à variante Docker `tunnel`. O serviço é iniciado com
`bash scripts/tunnel.sh up --build -d`, tem reinício automático e diagnóstico
em `http://127.0.0.1:8085/readyz`. Credenciais são montadas por referência fora da
imagem; dados ficam no mesmo volume persistente do Fitness.

Veja [configuração, autenticação Garmin no container e teste no ChatGPT](docs/tunnel.md).

## Ferramentas

| Ferramenta | Função |
| --- | --- |
| `connection_status` | Estado local do SQLite, catálogo e presença da sessão Garmin |
| `diet_list_inventory` | Lista alimentos disponíveis, com paginação e última atualização |
| `diet_update_inventory` | Inclui (`add`) ou exclui (`remove`) o registro por nome, com chave idempotente |
| `diet_list_kitchen_equipment` | Lista utensílios e eletrodomésticos disponíveis em uma cozinha, com descrição opcional e paginação |
| `diet_update_kitchen_equipment` | Cadastra, descreve ou remove disponibilidade por declaração explícita, com chave idempotente |
| `diet_get_goals` / `diet_update_goals` | Consulta e define metas opcionais fixas ou por kg, com vigência e histórico |
| `diet_calculate_nutrients` | Calcula ingredientes e total sem registrar refeição ou alterar inventário |
| `diet_search_foods` | Busca TACO, USDA, catálogo adicional e alimentos cadastrados |
| `diet_create_food` / `diet_update_food` | Cadastro/correção por base nutricional em g ou ml |
| `diet_record_meal` | Registra alimentos em g/ml; calcula nutrientes no servidor |
| `diet_list_meals` | Consulta refeições, IDs e versões; siga `next_offset` |
| `diet_update_meal` / `diet_delete_meal` | Corrige/exclui com `expected_version` |
| `diet_get_consumption_totals` | Totais de todos os registros no período, sem limite de página |
| `garmin_get_sleep` / `garmin_get_daily_activity` | Sono, passos e calorias diárias |
| `garmin_get_recovery` | Prontidão, status/carga, balanço de quatro semanas, HRV e Body Battery |
| `garmin_list_activities` / `garmin_get_activity` | Atividades, detalhes, voltas e séries |
| `garmin_get_body_measurements` | Peso/composição, mantendo IDs e versões da origem |
| `garmin_list_workouts` / `garmin_get_workout` | Treinos prescritos salvos |
| `garmin_get_workout_types` / `garmin_search_exercises` | Tipos e catálogo para montar payloads nativos |
| `garmin_list_scheduled_workouts` | Agenda por período e IDs de agendamento |
| `garmin_create_workout` | Cria payload nativo e opcionalmente agenda |
| `garmin_delete_workout` / `garmin_delete_scheduled_workout` | Exclui treino ou somente ocorrência da agenda |
| `garmin_record_body_measurement` / `garmin_delete_body_measurement` | Registra/remove medidas no Garmin |

Datas `start_date` e `end_date` são inclusivas no fuso configurado. Nas leituras
Garmin, siga `next_start_date` mantendo `end_date`, ou `next_offset`, até `null`.
`partial=true` e `errors` indicam falhas, não ausência de dados. Leituras preservam
unidades Garmin (peso pode vir em gramas); escrita de peso usa kg e percentuais 0–100.

Escritas publicam imediatamente; interpretação de texto e prescrições fica no cliente/skills.
Treino criado/agendado não comprova sincronização com o relógio.

### Consistência de escritas

Reutilize a mesma `idempotency_key` e argumentos para repetir criações Garmin,
registro de medidas, alimentos e refeições. Chaves com conteúdo diferente são recusadas.
O diário Garmin em `garmin/operations.sqlite` salva etapas antes das chamadas externas:
uma criação concluída não é repetida quando só o agendamento foi recusado.

Falhas de rede, HTTP 5xx ou importações FIT sem confirmação preservam estado incerto.
`outcome_unknown` bloqueia repetição automática; consulte o estado remoto antes de
decidir uma nova operação. Upload FIT aceito sem `successes`, ou com `failures`,
não é apresentado como medida registrada. A geração FIT é Go e omite valores
desconhecidos, preservando zeros explícitos. Restrições de representação FIT são validadas.

No `diet`, corrigir um alimento não muda refeições anteriores. Trocar os itens de
uma refeição recalcula com o catálogo atual; editar apenas notas/horário preserva
o snapshot nutricional. Quantidades estimadas podem ser marcadas `estimated`.
Totais representam apenas o que foi registrado. Veja [dados nutricionais](docs/nutrition-data.md).

Cadastros em `nutrition_basis.nutrients` ou `per_100g` aceitam `calcium_mg`,
`vitamin_b12_ug` (microgramas), `vitamin_c_mg`, `potassium_mg` e `iron_mg`.
Todos são opcionais; omitidos/null ficam desconhecidos. Refeições calculam esses
valores pelas quantidades e preservam snapshots; totais identificam contribuições
incompletas em `partial_nutrients`. `complete` indica calorias, proteínas, carboidratos,
lipídios saturados, insaturados e fibras conhecidos, sem exigir micronutrientes. A TACO incorporada fornece
quatro deles quando disponíveis; B12 exige outra fonte identificada no cadastro.
`saturated_fat_g` e `unsaturated_fat_g` informam lipídios saturados e insaturados
em gramas, com valores opcionais e totais parciais. Na TACO, insaturados são a
soma de mono e poli-insaturados conhecidos da mesma linha. As calorias vêm da
fonte nutricional. As tabelas mostram a soma em uma coluna “Lipídios”; gráficos usam uma barra “Lipídios”
com segmentos em dois tons próximos de amarelo;
critérios de sugestões continuam os mesmos.

O inventário guarda somente presença por alimento, incluindo sobras, preparos,
óleos e temperos; não controla quantidades e não sofre baixa ao registrar refeições.
Só declarações explícitas de disponibilidade/compra ou de que um alimento acabou
devem alterá-lo. `diet_update_inventory` recebe `idempotency_key`, `action`
(`add`/`remove`) e `name`. A existência do registro representa presença: `remove`
executa `DELETE`, sem manter alimento indisponível ou campo `available`.
A listagem e o resultado de `add` retornam nome, versão e última atualização,
sem validade. `remove` retorna `item: null`, inclusive quando o nome já está ausente.
Uma nova inclusão após exclusão cria um registro com versão 1.
Bancos existentes são migrados automaticamente para o schema 4 ao abrir,
excluindo os antigos registros indisponíveis e removendo as colunas `available`
e `expires_on`. Os alimentos presentes e o histórico de operações são preservados.
As chaves antigas continuam reservadas: operações que incluíam
validade não devem ser reenviadas com conteúdo diferente usando a mesma chave.
Nomes normalizam caixa, acentos e espaços, sem unir marcas ou preparos diferentes.
Um retry retorna o resultado original sem desfazer alterações posteriores; consulte
`diet_list_inventory` para o estado atual e siga `next_offset` até null.
Não há skill de gerenciamento de estoque de alimentos nesta versão; a de receitas apenas o lê.
`diet_calculate_nutrients` recebe `items` no mesmo formato do registro e retorna
`items` calculados e `nutrients`, sem exigir horário ou chave e sem criar consumo.

### Utensílios e eletrodomésticos

O inventário de uma única cozinha fica no mesmo SQLite, separado dos alimentos.
`diet_list_kitchen_equipment` lista apenas itens disponíveis, com `name`,
`description` (texto ou null), `available`, `version`, `updated_at`, `storage=local`
e paginação por `limit`/`offset`; siga `next_offset` até null. A descrição e a última
atualização refletem declarações, não especificações verificadas ou disponibilidade atual.

`diet_update_kitchen_equipment` recebe `idempotency_key`, `action` (`add`/`remove`),
`name` e `description` opcional. Em `add`, a descrição substitui o texto completo;
omitir preserva enquanto disponível, null ou texto vazio apaga. Ao complementar,
preserve os detalhes conhecidos. `remove` não aceita descrição. Readição sem nova
descrição começa com características desconhecidas. Nomes normalizam apenas caixa,
acentos e espaços; sinônimos não são unidos automaticamente e itens como panela
grande e pequena permanecem distintos. Replays retornam o resultado original sem
reaplicar a alteração; consulte a listagem para obter o estado atual.

Cadastro, atualização e remoção ocorrem pela conversa, somente por declarações
explícitas, sem skill adicional. Consulte a listagem antes de alterar e esclareça
ambiguidades. Para vários itens, cada operação tem sua chave: confirme sucessos e
pergunte somente pelas pendências. Empréstimos pontuais de itens de terceiros valem
apenas no contexto. Há somente disponível ou removido, sem quantidades ou manutenção.

A skill de sugestões consulta utensílios, adapta técnicas, etapas e porções quando
viável e pergunta pelos itens necessários ainda não confirmados, inclusive básicos.
Pode apresentar opções viáveis junto de propostas pendentes. Detalhes técnicos são
perguntados apenas quando determinam a viabilidade. Respostas sobre disponibilidade
são usadas no contexto da recomendação, sem alterar o inventário pela skill.
O gerenciamento permanece na conversa, fora dela; não se inventam especificações.
Delivery não exige esse inventário. A skill de registro de refeições não foi alterada.
Diários novos começam com inventário de utensílios vazio.

## Desenvolvimento e verificação

Instale as dependências Python de validação em um ambiente virtual
(`python3 -m pip install -r requirements-dev.txt`) antes de executar os checks.

```sh
make check
make lint
make build
python3 scripts/smoke.py
```

`make lint` instala o golangci-lint na versão fixada em `.golangci-lint-version`
em `bin/` e executa os linters padrão e a verificação de formatação gofmt.
A primeira execução requer acesso à internet e `curl`. A configuração fica em
`.golangci.yml`; o workflow `golangci-lint` usa a mesma versão em pushes e pull requests,
conforme a [integração oficial](https://github.com/golangci/golangci-lint-action).

Os testes usam SQLite temporário, SDK MCP real e HTTP simulado. Cobrem refeições,
cadastros, criação e abertura do banco, concorrência, paginação, falhas parciais,
isolamento entre módulos, replay após reinício, escritas incertas e bytes/CRC do FIT.
O smoke test inicia o binário por stdio com diretório temporário, descobre as 32
ferramentas, verifica inventários de alimentos e utensílios, calcula uma sugestão sem consumo e registra uma
refeição sintética sem conta Garmin.

Autenticação, leitura paginada de sono, listagem de atividades e resumo de uma
atividade foram verificados pela conexão Meu Fitness. Resultados e limites da
verificação estão em [tunnel.md](docs/tunnel.md). Escritas de treinos/medidas e entrega
ao relógio ainda precisam de validação real. Testes simulados não comprovam essas operações.

Veja [origem do código e atribuições](docs/provenance.md).

## Metas nutricionais

`diet_get_goals` consulta o conjunto vigente em `date` (hoje no fuso configurado
quando omitida). `diet_update_goals` salva um conjunto completo com
`idempotency_key`, `expected_version`, `effective_from`, `goals` e `source` opcional.
Cada nutriente é opcional; omiti-lo no novo conjunto remove sua meta. `{}` encerra
todas na vigência informada. Não há ferramenta de progresso.

Exemplo estrutural sintético de `goals`:

```json
{
  "protein_g": {"basis": "per_kg", "value": 1.5, "criterion": "target"},
  "calcium_mg": {"basis": "daily", "value": 800, "criterion": "minimum"}
}
```

São aceitos todos os nutrientes do diário. `daily` usa a unidade da chave por dia;
`per_kg` usa essa unidade por kg por dia. `criterion` aceita `target`, `minimum`,
`maximum` ou `range` (value inferior e max_value superior). Valores devem ser
finitos e não negativos. Metas de lipídios não criam metas para suas frações.

Bancos privados válidos no schema 2 recebem as tabelas de metas durante a migração
transacional para schema 4, sem alterar catálogo ou refeições. Cada conjunto vale até a
próxima data de vigência; mesma data usa a revisão mais recente. `version` é a
revisão global para controle de concorrência; `plan_version` identifica o conjunto
vigente na data consultada. Replay devolve a resposta original sem reaplicar ações.
Uma consulta sem metas retorna objeto vazio, diferente de falha de consulta.

O módulo diet salva fórmulas e não depende de Garmin. As skills consultam
`garmin_get_body_measurements`, selecionam a pesagem mais recente até o dia
avaliado, convertem a unidade e mostram peso/data/origem do cálculo. Sem peso,
fórmulas continuam disponíveis mas seus valores diários ficam indisponíveis.
Quando há metas vigentes, macros e fibras continuam nos gráficos; micronutrientes aparecem quando têm metas.
Todas as metas são reunidas em um único painel percentual, mantendo critérios,
valores e unidades nos rótulos. As skills de refeições e receitas apenas consultam
metas; criar, alterar ou encerrar metas fica fora dessas skills.
Receitas priorizam metas existentes. Sem metas, as skills confirmam registros ou
sugerem pelo menos três receitas viáveis com quantidades e preparo, sem números
nutricionais, gráficos ou consultas extras de consumo/Garmin. Os dados nutricionais
continuam sendo armazenados normalmente nas refeições. Falha ao consultar metas
é informada e não bloqueia o fluxo simples nem equivale à ausência de metas.
As novas ferramentas são incluídas por `diet.Diary.RegisterTools` (15 tools).

Metas `fat_g` referem-se à soma de saturados e insaturados usada na apresentação
atual. Essa chave existe somente nas metas; não reintroduz um total no catálogo.
Se uma classe estiver ausente ou parcial, a comparação com lipídios também é parcial.

## Biblioteca Garmin para outros servidores Go

O pacote público `github.com/ArthurSens/fitness-mcp/garmin` expõe as mesmas
ferramentas `garmin_` usadas pelo CLI. O CLI também consome essa fachada. A Barnes
continua fixada em v1.1.2. O host escolhe transporte, identidade, diretórios, fuso,
autorização e proteção dos tokens; a biblioteca não lê configuração do CLI.

`garmin.Register(server, service, observers...)` registra todas as ferramentas.
Cada definição inclui `Meta["fitness.required_scope"]` com `garmin:read` ou
`garmin:write`; os observadores opcionais recebem essas definições no registro,
sem precisar duplicar nomes no host. `diet.Diary.RegisterTools` oferece o mesmo contrato
com `diet:read`/`diet:write`. Observadores não devem modificar as definições.

Para armazenamento externo, configure `Service.Sessions` com um `SessionStore`
(`Load`/`Save` do JSON de tokens Barnes). Isso desabilita o cache plaintext de
tokens no disco: carregamento, renovação e exportação ocorrem em memória.
`DataDir` continua obrigatório para lock e diário técnico; `Location` deve ser
um fuso válido. Cada conta do host precisa de um diretório privado independente.
O host serializa `garmin.Login`, desconexão e ferramentas usando o mesmo
`garmin.Lock(ctx, DataDir)`; `Service.Execute` já adquire esse lock internamente.
Não envolva `Execute` novamente no mesmo lock.

`garmin.Login(ctx, email, password, store)` faz login sem MFA, verifica perfil e
salva tokens apenas após sucesso; retorna a identidade Garmin. Não persiste senha.
Para substituir também metadados de identidade atomicamente, o host pode capturar
os tokens em memória e persistir um envelope cifrado depois do retorno. MFA retorna
`mfa_unsupported` com orientação de contato com o time do MyFitness; CAPTCHA não
é automatizado. O CLI interativo existente mantém seu suporte a MFA.

No modo `Sessions`, o diário de escritas é separado também por hash da identidade
Garmin verificada, preservando replay após reconexão e isolando troca de conta.
Ele conserva fingerprints e o estado técnico necessário à idempotência, sem salvar
os payloads completos de treino ou as consultas de saúde. `SessionError`, opcional,
notifica o host de falhas sob o lock para sinalizar reconexão. O host deve proteger
os tokens e nunca registrar argumentos de login nem resultados pessoais.
