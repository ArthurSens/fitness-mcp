# Meu Fitness: servidor local e skills no GitHub

O mesmo repositório contém o servidor Go e as skills. O pacote do marketplace
referencia o aplicativo **Meu Fitness** existente, conectado ao servidor local
pelo Secure MCP Tunnel. Não inicia um segundo MCP por stdio no cliente.

```text
ChatGPT → plugin Meu Fitness
          ├── skills/ vindas do GitHub
          └── aplicativo existente → túnel → servidor Go no container local
```

## Identidade e arquivos

- `plugin.json`: pacote `fitness-mcp`, apresentado como Meu Fitness.
- `.app.json`: referência ao app `asdk_app_6b15cad117cc8191a0daf9b045bfac39`,
  copiada da exportação existente. Não contém tokens nem recria a conexão.
- `.agents/plugins/marketplace.json`: catálogo `arthursens-fitness`, com origem
  local `./`, sem `pluginId` de um pacote específico do workspace.
- `skills/fitness-log-meal/SKILL.md`: registro/correção/exclusão/repetição de refeições,
  cadastro por rótulo ou fonte e resumo visual com Garmin.
- `skills/fitness-recommend-recipes/SKILL.md`: sugestões para comer agora com leitura
  do inventário, contexto Garmin, cálculo por ingrediente e delivery explícito.
- `scripts/check_plugin.py`: valida identidade, referência ao app, ausência de
  nova conexão MCP e nomes de ferramentas usados pelas skills.

A origem `./` no catálogo é relativa à raiz do repositório. A identidade
`fitness-mcp` usada pelo servidor Go é independente do nome técnico do pacote.
O pacote inicial Fitness MCP 0.2.0 foi atualizado para reunir as skills e a
referência ao app Meu Fitness. É este pacote, com título Meu Fitness e origem
GitHub, que deve ser instalado para usar ambos em conjunto.

A página antiga `plugin_asdk_app_6b15cad117cc8191a0daf9b045bfac39` apresenta
automaticamente a conexão como um plugin, mas não é um pacote editável. A
tentativa documentada de migrá-la usando `pluginId` foi recusada pelo importador
com “The requested existing plugin was not found”. O pacote GitHub reutiliza
exatamente o mesmo app; não recria nem substitui a conexão, autenticação ou túnel.
O pacote GitHub anterior foi excluído da conta. Seu `pluginId` foi removido do
catálogo para que a sincronização possa criar um novo pacote a partir da origem,
sem tentar atualizar o plugin excluído. Depois de publicar esta correção na
`main`, execute **Sincronizar agora**, confira o novo pacote **Meu Fitness** em
**Admin → Plugins** e instale-o. O novo pacote terá outra identidade; use a URL
gerada pela importação. Não exclua nem desconecte o app original.

Em 06/12/2026, a sincronização da versão 1.0.1 foi concluída com um pacote
atualizado e zero falhas. O pacote foi instalado no ChatGPT; sua página mostrou
`fitness-log-meal`, `fitness-review` e o app original como **Conectado**, sem
indicação de uso exclusivo no desktop. O túnel local respondeu `ready` e
`make check` passou. Isso verifica instalação, composição do pacote e prontidão
do transporte; não comprova a seleção automática das skills ou escritas Garmin.

Referências oficiais: [empacotamento](https://developers.openai.com/plugins/build/plugins),
[referência ao app existente](https://learn.chatgpt.com/docs/enterprise/plugin-management#reference-an-existing-app-with-appjson)
e [migração para GitHub](https://learn.chatgpt.com/docs/enterprise/plugin-management#move-an-existing-plugin-to-github-management).

## Desenvolvimento e validação

Requer Go conforme `go.mod`, Python 3 e as dependências de desenvolvimento:

```sh
python3 -m venv /tmp/fitness-plugin-dev
. /tmp/fitness-plugin-dev/bin/activate
python3 -m pip install -r requirements-dev.txt
make check
```

`make check-plugin` valida somente os arquivos do pacote. Python é usado apenas
no host/CI, não no servidor. Os argumentos das ferramentas devem seguir os
schemas MCP atuais. Validação estrutural não comprova a seleção automática da
skill pelo modelo; avalie também os cenários abaixo.

## Distribuir uma alteração

1. Altere ferramentas e respectivas skills na mesma alteração quando necessário.
2. Incremente `plugin.json.version`, execute `make check` e revise o diff.
3. Se houver mudança no servidor, publique a imagem e atualize o container local
   conforme [tunnel.md](tunnel.md), preservando volume, túnel e credenciais.
   Disponibilize primeiro um servidor compatível com as skills novas.
4. Publique o código na branch `main`. O marketplace do workspace acompanha essa
   branch. A sincronização automática verifica atualizações diariamente;
   **Admin → Marketplaces → arthursens/fitness-mcp → Sincronizar agora** antecipa
   a verificação.
5. Confira a revisão sincronizada, o relatório e a página do **Meu Fitness**,
   incluindo as skills presentes no pacote e o aplicativo existente. Abra um novo chat para
   validar descoberta e uma consulta de leitura.

Push de uma skill não reinicia o servidor. Sincronizar o marketplace não faz
upgrade do container local. Uma alteração apenas nas skills dispensa rebuild
ou reinício do servidor. Mantenha o Mac e Docker ativos para usar o túnel.

O fluxo stdio independente continua disponível pelo exemplo “Cliente MCP” do
README. Ele não integra o pacote GitHub do Meu Fitness. Não adicione `mcp.json`
ou `.mcp.json` à raiz desse pacote: a ligação é feita pelo aplicativo existente.
Não publique sessões, `.env`, bancos ou chaves. Não edite o cache do cliente.

## Cenários de revisão das skills

| Pedido / condição | Resultado esperado |
| --- | --- |
| Revisar semana com segunda página Garmin | Coletar páginas e declarar datas/unidades |
| Sono parcial ou Garmin indisponível | Explicar lacuna e preservar dados do diet disponíveis |
| Totais alimentares com refeições ausentes | Descrever consumo registrado sem concluir ingestão completa |
| Registrar “um prato de arroz” sem quantidade | Resolver gramas/preparo antes de gravar |
| Repetir um registro após falha | Reutilizar chave e conteúdo, sem duplicar automaticamente |
| Corrigir apenas horário de refeição | Preservar itens e snapshot nutricional |
| Revisar treino prescrito | Não tratar agenda como treino realizado nem alterar Garmin |

## Registro de refeições — versão 1.1.0

A skill aceita mídia combinada, esclarece duplicações e confirma quantidades
estimadas em uma única rodada. O servidor aceita bases variáveis e consumo em
g/ml, calorias obrigatórias e nutrientes opcionais com totais parciais explícitos.
O resumo inclui fibras, totais do dia e saldo parcial com o gasto total Garmin.
O renderizador opcional da skill usa Matplotlib no cliente, nunca no servidor.

Esta alteração precisa de **servidor atualizado antes da sincronização da skill**.
Além dos checks Go, valide o pacote e cenários de rótulo por 200 ml, nutriente
indisponível, conversão sem densidade, sequência de fotos ambígua, duplicação de
retry e Garmin indisponível. Dados reais e sincronização remota não são cobertos
pelos testes locais.


## Recomendação de receitas — versão 1.2.0

Inclui inventário persistente de presença (`diet_list_inventory` e
`diet_update_inventory`) e cálculo sem registro (`diet_calculate_nutrients`). A skill
`fitness-recommend-recipes` consulta o estoque e apresenta contexto do dia,
opções com nutrientes por ingrediente e preparo curto. Desde 1.3.1, exige pelo
menos três propostas, identificando impedimentos quando o estoque não as viabiliza.
Ela não altera estoque nem registra consumo; não há skill de gerenciamento de estoque
nesta entrega. Delivery depende de pedido explícito. Projeções de gasto são estimativas
feitas pelo modelo com os dados acessíveis, sem fórmula fixa no servidor.

Atualize o servidor antes de sincronizar o pacote 1.2.0. Os testes locais verificam
persistência, paginação, idempotência, cálculo sem escrita e os schemas MCP. A seleção
automática e a qualidade das sugestões precisam ser verificadas no cliente conectado.

| Pedido / condição | Resultado esperado |
| --- | --- |
| “O que posso jantar?” com estoque suficiente | Ler todo o inventário; opções com tabelas por ingrediente, fibras e totais calculados |
| Estoque sem azeite ou temperos | Não incluir esses ingredientes nem no preparo ou como opcionais |
| Estoque limitado | Explorar variações para ao menos três propostas e explicitar pendências inviáveis sem inventar ingredientes |
| Estoque vazio ou consulta falha | Distinguir ausência de falha; pedir disponibilidade, sem inventá-la |
| “Vou pedir delivery” | Sugerir pratos e refinar detalhes sem exigir estoque ou inventar composição exata |
| Ingrediente sem marca/composição | Opções resolvidas imediatamente e pergunta sobre rótulo junto delas |
| Garmin indisponível ou diário incompleto | Continuar, explicitando lacunas sem supor gasto zero ou jejum |
| Receita escolhida, sem consumo informado | Não gravar refeição nem baixar estoque |

## Apresentação visual das receitas — versão 1.3.0

A recomendação abre com barras de ingestão, gasto acumulado e projeção estimada,
além de pizza de proteínas, carboidratos e gorduras em gramas, com fibras indicadas
separadamente. Cada opção inclui foto compatível quando disponível, tabela de
ingredientes, preparo curto e barras de como ficaria o consumo diário de calorias,
proteínas, carboidratos, gorduras e fibras. Fotos de referência são identificadas.

As simulações somam cada opção separadamente ao mesmo dia registrado. Escalas e
cores se mantêm entre opções; kcal e gramas ficam em painéis separados. Sem dados
completos, os gráficos identificam desconhecidos e somas parciais, sem inventar zeros
ou proporções. O renderizador opcional `render_recommendations.py` reutiliza funções
do script de registro, com Matplotlib somente no cliente. O contrato está no início
do script e as imagens são produzidas sem gravar consumo ou estoque.

Esta versão altera apenas o pacote e validações no cliente; não exige rebuild do
servidor 1.2.0. `make check-charts` verifica dados de simulação com fixtures
sintéticas, sem Matplotlib. A inspeção visual do renderizador exige Matplotlib.


## Três opções e exibição dos gráficos — versão 1.3.1

A skill exige pelo menos três propostas numeradas, inclusive delivery. Mantém
a restrição ao inventário e explicita pendências quando não houver dados ou
alimentos para três receitas viáveis, sem fabricar disponibilidade.

A geração e incorporação dos gráficos passam a ser uma etapa explícita antes da
resposta final. O renderizador gera `charts.md` com imagens incorporáveis; no
ChatGPT usa `sandbox:/mnt/data/...` e em clientes locais caminhos absolutos. Links
para download, código e tabelas não substituem gráficos por conveniência. Uma falha
real precisa ser diagnosticada e informada, sem alegar renderização inexistente.

Isso corrige instruções permissivas e a ausência de orientações de incorporação.
Os testes locais não comprovam a renderização em um chat específico; a validação
no cliente conectado continua necessária após publicar e sincronizar o pacote.

## Metas nutricionais — versão 1.5.0

Inclui diet_get_goals e diet_update_goals, vigência e histórico, regras diárias
fixas ou por kg. As skills resolvem peso pela ferramenta Garmin já existente.
Receitas priorizam metas; sem metas, usam gasto Garmin. Os gráficos mantêm macros
e fibras e acrescentam um único painel com todas as metas, em percentuais da referência,
preservando valores e unidades nos rótulos.
Dados parciais e falhas de consulta continuam explícitos. Atualize primeiro o
servidor compatível e depois sincronize o pacote; sincronização não reinicia o MCP.
Valide também consultas sem metas, apenas proteína, micronutriente com valor
parcial, fórmula sem peso Garmin, edição de meta e correção de refeição em outro dia.
