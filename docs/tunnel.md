# Túnel privado OpenAI

O Fitness usa seu próprio Secure MCP Tunnel. O servidor Go continua por stdio,
supervisionado pelo cliente oficial `tunnel-client` no mesmo container. O cliente
abre apenas conexões de saída para a OpenAI. A porta de diagnóstico é publicada
somente em `127.0.0.1:8085`, sem conflito com os MCPs anteriores.

Documentação oficial: https://developers.openai.com/api/docs/guides/secure-mcp-tunnels

## Conexão configurada

- Túnel: `tunnel_6b15ca97082c8191beaafc0ce494f25c` (`Meu Fitness`).
- Organização Platform: ArthurSens.
- Workspace ChatGPT: Power of friendship.
- App/conexão original: [Meu Fitness](https://chatgpt.com/plugins/plugin_asdk_app_6b15cad117cc8191a0daf9b045bfac39).
- Pacote com skills sincronizadas do GitHub: **Meu Fitness**, em **Admin → Plugins**
  após a [sincronização do marketplace](plugin-marketplace.md).
  Reutiliza o app acima; veja [manutenção do pacote](plugin-marketplace.md).
- Cliente oficial: v0.0.23, com SHA-256 verificado para amd64 e arm64 no Dockerfile.

O ID do túnel não é credencial. A chave runtime permanece fora da imagem e do Git.
`.tunnel.env` guarda somente o ID e o caminho do arquivo da chave. Uma chave runtime
existente de Tunnels Read + Use foi reutilizada por referência, sem modificar o
arquivo original ou as credenciais dos outros serviços. O arquivo referenciado
precisa continuar disponível; execute o configurador novamente para trocar o caminho.

## Configurar em outra instalação

1. Na Platform, crie um túnel e associe a organização Platform e o workspace ChatGPT
   desejados. Criação exige Tunnels Read + Manage; execução exige Read + Use.
2. Configure o ID e um arquivo privado de chave runtime:

```sh
bash scripts/configure-tunnel.sh tunnel_ID /caminho/absoluto/tunnel_api_key
```

Sem argumentos, o script pede o ID e, se necessário, uma chave com entrada oculta.
Uma chave nova é salva apenas em `.secrets/tunnel_api_key`, com permissão 600.
Não use uma admin key no processo de execução.

3. Inicie o serviço:

```sh
bash scripts/tunnel.sh up --build -d
curl -fsS http://127.0.0.1:8085/readyz
bash scripts/tunnel.sh ps
```

4. Em ChatGPT Plugins → Adicionar → Adicionar servidor MCP personalizado,
   selecione Conexão: Túnel e o ID correspondente. A camada MCP usa **Sem
   autenticação**: o transporte é autenticado pela chave do túnel. Crie o plugin
   privado e conecte-o. Mantenha o container ativo na descoberta e nas chamadas.

## Diagnóstico e manutenção

```sh
# Verifica perfil/cliente do túnel sem consultar dados de saúde:
bash scripts/tunnel.sh run --rm --no-deps fitness doctor
# Estado local do Fitness, sem rede Garmin:
bash scripts/tunnel.sh exec fitness fitness-mcp doctor
# Prontidão do transporte:
curl -fsS http://127.0.0.1:8085/readyz
# Logs, com rotação local configurada:
bash scripts/tunnel.sh logs --tail 30
# Parar/iniciar preservando dados e configuração:
bash scripts/tunnel.sh stop
bash scripts/tunnel.sh up -d
```

`/readyz` não comprova autenticação Garmin. Para autenticar a nova implementação,
use o CLI no volume do container:

```sh
bash scripts/tunnel.sh run --rm -it --no-deps fitness local garmin login
bash scripts/tunnel.sh run --rm -T --no-deps fitness local doctor --garmin
```

O processo ativo e o login compartilham o lock do módulo Garmin no volume
`fitness-mcp_fitness_data`. Sessões Python não são copiadas automaticamente.

Em caso de limitação HTTP 429 durante o login, é possível importar uma sessão DI
existente com autorização explícita. Primeiro pare o serviço de origem que renova
essa sessão; depois envie seu arquivo privado diretamente por stdin, sem imprimir
o conteúdo no terminal ou no chat:

```sh
bash scripts/tunnel.sh exec -T fitness fitness-mcp garmin import-session --stdin < /caminho/privado/garmin_tokens.json
bash scripts/tunnel.sh exec -T fitness fitness-mcp doctor --garmin
```

O importador não altera o arquivo de origem e não sobrescreve sessão já existente
no destino. Não mantenha duas cópias ativas renovando o mesmo refresh token.

O diário alimentar também usa esse volume e funciona sem autenticação Garmin.
Não remova o volume para preservar refeições, sessão e journal de escritas.

Mantenha o Mac ligado, acordado e o Docker ativo. `restart: unless-stopped`
retoma o serviço quando o Docker volta. Não execute duas instalações ao mesmo
tempo com o mesmo túnel e diário.

### Diagnóstico do transporte

O cliente expõe `/metrics` em formato Prometheus. `/readyz` indica prontidão,
mas não comprova polling recente nem entrega de respostas. Consulte a idade do
último poll bem-sucedido, erros de polling, filas e respostas finais aceitas.

```sh
bash scripts/tunnel.sh exec fitness tunnel-client --version
bash scripts/tunnel.sh exec fitness curl -fsS http://127.0.0.1:8080/health/control-plane
bash scripts/tunnel.sh exec fitness curl -fsS http://127.0.0.1:8080/health/dispatcher
bash scripts/tunnel.sh exec fitness tunnel-client doctor --profile fitness --profile-dir /tmp/fitness-tunnel --health.listen-addr 127.0.0.1:0 --explain
```

O `doctor` usa uma porta efêmera para não conflitar com o listener ativo.
Na 0.0.23 o painel `/ui` é desabilitado por padrão; saúde e métricas continuam
disponíveis. Consulte `/health/*` por loopback dentro do container.

Uma resposta não entregue pode corresponder a uma escrita já concluída.
Preserve a idempotência e confira o diário antes de repetir. Falhas de telemetria
não falham operações MCP; seus diagnósticos registram apenas sinal e categoria.

## Teste pela OpenAI

No plugin Meu Fitness, selecione **Testar no chat** e peça somente:

- `connection_status`;
- `garmin_search_exercises` com `query=squat` e `limit=2`;
- `diet_search_foods` com `query=banana prata` e `limit=2`.

Essas chamadas verificam transporte, descoberta e execução sem registrar
refeições nem criar treinos ou medidas. Consultas Garmin autenticadas são uma
etapa separada, depois do login local. O catálogo de exercícios é offline.

### Verificação inicial em 06/12/2026

- Container `fitness-mcp-fitness-1` saudável, `/readyz` retornando `ready`.
- `tunnel-client doctor` retornou `RESULT ok`.
- Plugin criado, conectado e listado na conta ChatGPT.
- [Chat de teste](https://chatgpt.com/c/6b15cb02-3304-83e9-a40a-a73d35bf9474):
  três chamadas de leitura concluídas usando a integração Meu Fitness.
- Status local: SQLite pronto, 597 alimentos, `session_present=false` para Garmin.
- Exercícios: Banded Squat e Banded Squat to Press.
- Alimentação: Banana, prata, crua (`taco:182`).

Nenhuma escrita ou consulta de saúde autenticada foi feita nesse teste inicial.

### Verificação autenticada em 06/12/2026

O login novo recebeu HTTP 429. Com autorização explícita do operador, o container
o container Garmin anterior foi parado e sua sessão DI foi convertida por stdin
para o volume privado do Fitness. O arquivo original foi preservado; nenhum token
foi impresso ou incluído no repositório. Mantenha o container antigo parado para
evitar renovação concorrente da mesma sessão.

- `doctor --garmin` confirmou `garmin_authenticated=true`.
- Pelo mesmo chat de teste, usando apenas Meu Fitness, a leitura de sono percorreu
  três páginas até `next_start_date=null`.
- A listagem de atividades respondeu e o resumo de uma atividade retornada foi
  lido com `garmin_get_activity`, `section=summary`.
- O container Fitness permaneceu em execução e o Garmin antigo, parado.

Foram feitas somente leituras. Valores de saúde, identificadores de atividades e
localização não são registrados aqui. Escritas Garmin e entrega ao relógio não
foram validadas por esse teste.
