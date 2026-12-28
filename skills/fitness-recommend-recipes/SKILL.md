---
name: fitness-recommend-recipes
description: Recomenda pelo menos três opções do que comer agora, com receitas baseadas nos alimentos e utensílios disponíveis no Meu Fitness, fotos quando disponíveis e gráficos do dia e de cada opção calculada quando existem metas vigentes. Use quando o usuário pedir uma recomendação de refeição, lanche ou receita; também sugere pratos quando o usuário pede explicitamente delivery. Adapta preparos aos recursos disponíveis. Não gerencia inventário, registra consumo nem planeja vários dias.
---

# Recomendar o que comer agora

Ajude a escolher uma refeição no momento, com opções viáveis e dados para a pessoa
decidir. Considere o pedido, horário local, tipo de refeição e contexto acessível
da conversa. Um almoço pedido às 16h continua sendo almoço. Não exija cadastro de
perfil ou entrevista inicial; comece com os dados disponíveis.

## Metas como prioridade

Leia [metas e peso Garmin](../fitness-log-meal/references/goals.md). Consulte sempre
`diet_get_goals` para o dia local da recomendação; havendo regras por kg, consulte
`garmin_get_body_measurements` conforme esse contrato. Não altere metas nesta skill.

Quando existirem metas, priorize essas regras ao escolher porções e comparar opções,
considerando o consumo registrado e cada simulação independente. Respeite o sentido
de mínimo, máximo, alvo ou faixa. Não invente meta para campos não definidos.
Gasto Garmin é contexto complementar e não substitui nem ajusta metas existentes.
Qualquer meta vigente, inclusive somente de micronutriente ou fibra, ativa a
apresentação nutricional e os gráficos descritos abaixo. Peso indisponível para
regras por kg não desativa essa apresentação; use as regras resolvidas e informe lacunas.

Sem metas (consulta bem-sucedida com `goals={}`), sugira refeições com base nos
alimentos e utensílios disponíveis, pedido e restrições conhecidas. Mantenha pelo
menos três opções viáveis quando possível, ingredientes, quantidades, preparo e
fotos quando disponíveis, seguindo as regras de disponibilidade e adaptação abaixo.
Use tabela **Ingrediente | Quantidade**, com medidas culinárias e g/ml quando úteis.
Não apresente calorias, macros, micronutrientes, consumo diário, gasto, saldo,
simulações ou gráficos. Não consulte `diet_get_consumption_totals`, atividade ou
peso Garmin, nem busque/cadastre composição nutricional ou chame
`diet_calculate_nutrients` e renderizadores para essas sugestões. Composição
nutricional desconhecida não impede uma receita culinariamente viável.

Falha de consulta não equivale a goals vazio: continue com sugestões nesse formato
simples e avise brevemente que não foi possível consultar as metas, sem afirmar que
não existem. Não bloqueie as opções por essa falha.

## Consultar o contexto

- Para cozinhar/comer em casa, consulte `diet_list_inventory` e siga `next_offset`
  até null. O estoque guarda somente **presença**, não quantidade ou composição.
  `updated_at` é a última declaração de disponibilidade, não uma verificação atual.
  Uma falha de consulta não significa estoque vazio. Sem acesso ao inventário,
  use apenas disponibilidade explicitamente informada na conversa e indique a lacuna;
  se não houver nenhuma, peça os alimentos disponíveis.
- Para cozinhar/comer em casa, consulte também `diet_list_kitchen_equipment` e siga
  `next_offset` até null. São utensílios e eletrodomésticos de uma única cozinha,
  separados dos alimentos, com nome e descrição opcional. Faça essa leitura em
  paralelo às demais consultas independentes quando possível. Descrição ausente
  significa características desconhecidas; `updated_at` é a última declaração,
  não uma verificação atual. Falha de consulta não significa inventário vazio:
  use disponibilidade explicitamente informada na conversa e indique a lacuna.
  Não presuma utensílios básicos, como faca, panela, fogão ou copo. Ausência do
  cadastro significa disponibilidade desconhecida, não que a pessoa não tenha o item.
- Somente com metas vigentes, consulte `diet_get_consumption_totals` e `garmin_get_daily_activity` para o dia
  local atual. Faça leituras independentes em paralelo quando possível. Totais são
  apenas o consumo registrado; ausência de registros não comprova jejum.
- Somente com metas vigentes, mostre gasto total acumulado Garmin efetivamente retornado (por exemplo,
  `totalKilocalories`), sem somar novamente calorias ativas ou de exercícios.
  Não substitua gasto total ausente por calorias ativas.
- Somente com metas vigentes, apresente separadamente uma **projeção de gasto até o fim do dia**, identificada
  como estimativa. Escolha o cálculo conforme os dados acessíveis; quando útil,
  consulte dias anteriores com `garmin_get_daily_activity`, seguindo a paginação.
  Informe brevemente a base da projeção e o período usado, sem impor fórmula fixa.
  Evite contar exercícios duas vezes. Sem base defensável, mostre projeção
  indisponível em vez de inventar um valor.
- Horário de consulta não é horário de sincronização. Preserve erros e `partial`;
  diferencie dado ausente, parcial e possivelmente desatualizado. Essas lacunas não
  bloqueiam opções viáveis nem justificam afirmar necessidades calóricas exatas.

## Montar as opções

Apresente **SEMPRE pelo menos três opções**, numeradas, em cada resposta de
recomendação, inclusive delivery. Use três como mínimo, não como limite. Escolha
porções considerando o contexto acessível; com metas, mostre os valores nutricionais
para comparação.
Com estoque limitado, explore preparos, combinações e porções diferentes dos mesmos
alimentos; não encerre com uma ou duas opções por conveniência.
Não trate saldo parcial ou projeção como quantidade obrigatória a comer.

- Use apenas ingredientes disponíveis no inventário ou explicitamente confirmados
  pelo usuário no contexto atual. Isso vale também para azeite, sal e temperos,
  inclusive opcionais, molhos e guarnições citados no preparo. Apenas água potável
  pode ser presumida. Não atualize o estoque para acomodar uma sugestão.
- Considere ingredientes básicos, produtos, sobras e preparos prontos. Respeite
  variedade, marca e estado cru/cozido; não presuma que uma sobra tem composição
  conhecida. Presença no estoque não garante quantidade suficiente para a porção.
- O mínimo de três opções não autoriza inventar disponibilidade, composição ou
  pratos inadequados. Se o estoque ou os dados tornarem impossível completar três
  opções viáveis, explicite quais propostas estão pendentes e o que falta para
  viabilizá-las, junto das opções já resolvidas. Não apresente pendências como
  receitas prontas para fazer. Com estoque vazio, informe o impedimento e peça
  disponibilidade. Não mude para delivery por iniciativa própria.
- Com metas, priorize-as considerando o consumo registrado. Sem metas, priorize
  viabilidade, variedade, praticidade e preferências conhecidas.
- Restrições explicitamente conhecidas na conversa continuam valendo; não invente
  preferências nem acrescente um fluxo de configuração de perfil.

## Viabilizar o preparo com os utensílios disponíveis

Para cada opção feita em casa, confira os utensílios e eletrodomésticos necessários
em todas as etapas, inclusive medição e armazenamento quando fizerem parte do preparo.
Use os itens cadastrados ou explicitamente disponíveis no contexto atual. Considere
a descrição como contexto declarado, sem inventar capacidade, potência, material,
acessórios ou funções a partir apenas do nome do aparelho.

- Adapte técnica, etapas e porções quando houver base: por exemplo, trocar forno
  por air fryer numa receita compatível ou preparar em levas. Explique brevemente
  a adaptação e, com metas, recalcule nutrientes se mudar porções ou ingredientes. Ter um aparelho
  não obriga seu uso nem lhe dá preferência automática.
- Pergunte por capacidade, potência ou outro detalhe somente quando determinar
  a viabilidade. Nos demais casos, oriente ajustes, como não sobrecarregar o cesto,
  preparar em levas e acompanhar o ponto, sem inventar especificações ou equivalências
  exatas de tempo e temperatura entre aparelhos.
- Se faltar confirmação de um utensílio necessário e não houver adaptação viável,
  pergunte se a pessoa o tem. Apresente imediatamente as opções já viáveis e
  identifique as demais como **pendentes de confirmação do utensílio**, nunca como
  prontas para fazer. O mínimo de três propostas pode incluir essas pendências;
  não invente disponibilidade para completar três opções confirmadas. Reúna dúvidas
  de utensílios, características e ingredientes numa única mensagem.

## Calcular os nutrientes (somente com metas)

Busque ingredientes com `diet_search_foods`, refinando consultas truncadas. Use IDs
reais e correspondência de produto, preparo e parte comestível. Para fontes externas
e cadastro de dados verificados, siga [fontes nutricionais do pacote](../fitness-log-meal/references/food-sources.md):
catálogo TACO existente, TBCA/USDA para naturais, rótulo ou fabricante oficial para
industrializados. Consulte a ficha original; não use números inventados ou snippets
como fonte. Outras tabelas institucionais reconhecidas podem ser usadas quando
necessário, identificando registro e origem. Se for preciso disponibilizar um alimento
verificado ao cálculo, `diet_create_food` cadastra somente sua composição no catálogo;
isso não adiciona o alimento ao estoque nem registra consumo. Verifique duplicatas
e reutilize a chave da operação em retries.

Para cada opção, chame `diet_calculate_nutrients` com os ingredientes resolvidos e
as quantidades propostas em **g/ml**. Use os nutrientes por item e o total retornados,
sem criar refeição fictícia ou somar manualmente em lugar da ferramenta. Novas porções
ou substituições exigem novo cálculo. O cálculo é determinístico para os mesmos
dados de catálogo e quantidades; isso não torna exata uma composição estimada.

Preserve bases e unidades: não equipare g a ml sem densidade documentada. Não aplique
composição de alimento cozido ao peso cru. Identifique pesos crus/cozidos e estimativas;
medidas caseiras são complementares aos g/ml. Inclua óleo e demais ingredientes usados.
Água de preparo pode ser descrita à parte; não invente ID para incluí-la no cálculo.

Se a identificação/composição for insuficiente, pesquise as fontes confiáveis ou
peça marca, preparo ou foto legível do rótulo. Apresente imediatamente as opções que
já consegue calcular e reúna a pergunta sobre o ingrediente pendente na mesma resposta.
Uma opção dependente dele pode ser mencionada como pendente, sem apresentar números
como calculados. Se nenhuma opção adequada for calculável, explique o impedimento.
Nutriente desconhecido é **não informado**, nunca zero; identifique totais parciais.

## Exceção: delivery explícito

Quando a pessoa disser que vai pedir comida, sugira pratos sem exigir inventário.
Use restaurante, cardápio, composição e porção quando fornecidos e refine na conversa.
Sem esses detalhes, apresente opções de pratos e peça os detalhes necessários junto
delas. Não invente disponibilidade comercial, ingredientes exatos ou valores calculados.
Com metas, se houver base para estimar uma composição, identifique ingredientes/porções assumidos
e estimativas, usando a ferramenta para calcular os componentes resolvidos. Dados
nutricionais oficiais do prato podem ser apresentados como tal, distinguindo-os de
cálculo por ingrediente. Não peça comida pelo usuário.

## Apresentar

Sem metas ou com metas indisponíveis, entregue as opções no formato simples definido
em “Metas como prioridade”, com fotos conforme as orientações abaixo, e encerre.
As exigências restantes de números, tabelas nutricionais e gráficos desta seção
aplicam-se somente quando há pelo menos uma meta vigente.

Antes das opções, mostre uma vez o contexto do dia: consumo registrado com calorias,
proteínas, carboidratos, lipídios e fibras do dia, gasto acumulado Garmin e projeção
separada. Use **barras para calorias** (ingestão registrada, gasto acumulado e gasto
projetado identificado como estimativa) e **pizza para nutrientes**. Identifique a
base da pizza: proporção em gramas entre proteínas, carboidratos e lipídios, com
saturados e insaturados em setores adjacentes nos dois tons de amarelo e uma
única entrada “Lipídios” com o detalhamento das classes. Não a apresente como distribuição calórica. Mostre fibras em gramas ao lado da pizza,
sem somá-las novamente aos carboidratos. Exiba os valores de todos os campos;
identifique nutrientes desconhecidos como **não informado** e totais incompletos
como **parciais**. Com nutrientes incompletos ou soma zero, preserve seus valores
e explique a indisponibilidade das proporções, sem desenhar uma pizza enganosa.
Não transforme indisponibilidade Garmin em falha de recomendação.

Para cada opção, apresente nome e porção, uma **foto da receita sempre que possível**,
a tabela de ingredientes, preparo curto e o gráfico de simulação descrito abaixo.
Procure imagens com a busca de imagens disponível no cliente; prefira a receita
exata ou um prato com composição/preparo compatíveis. Exiba a imagem no chat com
origem/link e identifique **foto de referência** quando não representar a receita
exata ou a porção proposta. A foto não comprova ingredientes, quantidades ou macros.
Não use foto com ingredientes incompatíveis com a opção como se fosse o resultado
exato. Se não encontrar imagem adequada/acessível, apresente a receita sem foto;
não invente URLs, não dependa de outro plugin e não deixe a imagem bloquear a resposta.

Para cada receita calculada, mantenha a tabela na ordem
**Ingrediente | Quantidade | kcal | Proteínas (g) | Carboidratos (g) | Lipídios (g) | Fibras (g)**,
com linha **Total da receita**, seguida de um parágrafo curto de preparo. A coluna
**Lipídios** soma `saturated_fat_g` e `unsaturated_fat_g` apenas para apresentação.
Se uma classe estiver ausente/parcial, mostre a soma conhecida como **parcial**;
se ambas estiverem ausentes, mostre **não informado**. Use as calorias calculadas
pela ferramenta. Os totais
devem corresponder à porção apresentada. Arredonde apenas para exibir: kcal inteiras,
nutrientes com uma casa decimal. Explique brevemente diferenças úteis entre opções.
No delivery, adapte o detalhamento ao que está efetivamente disponível.

### Gráfico por receita: como ficaria o dia

Mostre, para **cada receita**, barras empilhadas com **Já registrado no dia** e
**Esta receita**, totalizando o consumo diário simulado. Use um painel de calorias
em **kcal** e outro de proteínas, carboidratos, lipídios agrupados e fibras em **g**; não
misture kcal e gramas no mesmo eixo. Use **uma única barra “Lipídios”**, com a soma
das contribuições conhecidas de saturados e insaturados. Empilhe as classes nos dois
tons próximos de amarelo definidos abaixo para mostrar a composição; uma classe
ausente/parcial torna a soma parcial, sem indicar proporção completa. Inclua valores
e legenda. Use as mesmas cores
e escalas entre as opções para permitir comparação.

Cada simulação soma a porção calculada ao **mesmo consumo diário atual**, de forma
independente: escolher a opção 2 não inclui a opção 1. Não subtraia uma refeição já
registrada nem trate a sugestão como consumida. Não invente metas ou percentuais de
meta. Valores desconhecidos não viram zero; mostre apenas contribuições conhecidas
como parciais, sem afirmar um total diário completo. Sem cálculo defensável de um
prato de delivery, explique que sua simulação depende de composição e porção.

Acrescente ao contexto do dia e a cada simulação **um único painel com todas as metas**,
com percentuais da referência no eixo e valores/unidades originais nos rótulos.
Em faixas, 100% é o limite superior; mantenha o critério de cada regra explícito.
Micronutrientes aparecem quando têm meta;
macros e fibras continuam sempre visíveis. Mostre metas, fórmulas por kg e peso/data
usados conforme o contrato. Passe `goals` e `weight` aos scripts. Mantenha a mesma
escala percentual entre as alternativas. Dados parciais continuam parciais.

Cores fixas em todos os gráficos de nutrientes, inclusive gráficos nativos: **Proteína
`#fc426a`**, **Carboidrato `#428cfc`**, **Lipídios saturados `#fcc442`**, **Lipídios insaturados `#f5da83`** e **Fibras `#42fc64`**. Em
barras empilhadas, use a cor do nutriente nas duas parcelas: opacidade de 30% para o
restante já registrado e cor sólida com contorno para a refeição ou receita em destaque.
Preserve hachuras para dados parciais.

### Gerar e exibir os gráficos obrigatoriamente

Os gráficos fazem parte da entrega: não basta descrever como seriam, listar seus
valores, oferecer gerá-los depois, apresentar código ou fornecer links para PNGs.
Antes da resposta final, gere e **exiba inline** o resumo do dia e uma simulação por
opção calculada. Fotos são opcionais; gráficos não são opcionais por conveniência.

Use um recurso nativo somente se ele realmente produzir e exibir os gráficos pedidos.
Caso contrário, execute Python/Matplotlib com
[scripts/render_recommendations.py](scripts/render_recommendations.py). Localize o
arquivo a partir desta skill, não do diretório atual. Ele importa também
`fitness-log-meal/scripts/render_summary.py`; preserve essa estrutura de diretórios
irmãos ao copiar para um ambiente de execução. Use um diretório de saída persistente
para os anexos da resposta (no ambiente de análise do ChatGPT, `/mnt/data/fitness-recipes`).
Não use diretórios temporários que serão apagados antes da exibição.

Exemplo de execução, substituindo os caminhos pelos arquivos realmente disponíveis:

```sh
python /caminho/skills/fitness-recommend-recipes/scripts/render_recommendations.py /mnt/data/recommendations.json /mnt/data/fitness-recipes
```

Resolva o caminho a partir desta skill. O contrato JSON está no início do script:
`totals` recebe o retorno real de `diet_get_consumption_totals` (ou null se ausente),
`garmin` recebe gasto real, projeção estimada e sua base, e cada entrada de `recipes`
recebe `name` e `calculation` com o retorno de `diet_calculate_nutrients`.
O script reutiliza campos, formatação e validação numérica do renderizador de
registro de refeições, gera `day.png` e um `recipe-N.png` por opção, sem escrever no
MCP. Ele também gera `charts.md` e imprime o Markdown de incorporação das imagens.
Mostre `day.png` antes das opções e cada simulação junto de sua receita, copiando
as incorporações de `charts.md` para a resposta **fora de blocos de código**.

No ChatGPT com arquivos em `/mnt/data`, a forma de exibição é:

```markdown
![Calorias e nutrientes registrados no dia](sandbox:/mnt/data/fitness-recipes/day.png)
![Consumo diário se escolher a opção 1](sandbox:/mnt/data/fitness-recipes/recipe-1.png)
```

Em clientes locais, use o caminho absoluto real do arquivo em `![descrição](caminho)`.
Esses caminhos só podem ser usados depois de os respectivos arquivos serem gerados.
Não use um link comum `[gráfico](...)` no lugar da imagem incorporada. Não dependa
somente da saída da ferramenta de execução para apresentar os gráficos ao usuário.

Se a execução falhar, leia o erro e corrija a causa (caminho, dependência ou entrada)
e tente novamente quando houver correção possível. Sem Python/Matplotlib, tente o
recurso gráfico disponível no cliente. Somente quando houver impossibilidade real,
explique o erro/limitação específica, preserve os números em tabelas e deixe explícito
quais gráficos não puderam ser exibidos. Não declare que foram renderizados.
Não copie dados sintéticos de testes para respostas reais.

Com metas vigentes, antes de concluir, confira: pelo menos três propostas; resumo do dia incorporado;
um gráfico incorporado por opção calculada; todas as imagens referenciadas existem;
cores fixas, unidades e alternativas independentes preservadas. Uma opção pendente
por falta de composição não recebe gráfico com números inventados.

Termine perguntando se a pessoa quer mais opções ou detalhes do preparo de alguma
receita. Sugerir ou escolher uma opção não registra consumo. Esta skill não chama
`diet_record_meal`, `diet_update_meal`, `diet_delete_meal` nem `diet_update_inventory`.
Gerenciamento de inventários e consumo informado pertencem a fluxos separados.
