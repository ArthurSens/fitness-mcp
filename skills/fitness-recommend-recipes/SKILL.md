---
name: fitness-recommend-recipes
description: Recomenda o que comer agora, com receitas baseadas no inventário do Meu Fitness, fotos quando disponíveis, gráficos do dia e simulações nutricionais por opção. Use quando o usuário pedir uma recomendação de refeição, lanche ou receita; também sugere pratos quando o usuário pede explicitamente delivery. Não gerencia inventário, registra consumo nem planeja vários dias.
---

# Recomendar o que comer agora

Ajude a escolher uma refeição no momento, com opções viáveis e dados para a pessoa
decidir. Considere o pedido, horário local, tipo de refeição e contexto acessível
da conversa. Um almoço pedido às 16h continua sendo almoço. Não exija cadastro de
perfil ou entrevista inicial; comece com os dados disponíveis.

## Consultar o contexto

- Para cozinhar/comer em casa, consulte `diet_list_inventory` e siga `next_offset`
  até null. O estoque guarda **presença**, não quantidade, validade ou composição.
  `updated_at` é a última declaração de disponibilidade, não uma verificação atual.
  Uma falha de consulta não significa estoque vazio. Sem acesso ao inventário,
  use apenas disponibilidade explicitamente informada na conversa e indique a lacuna;
  se não houver nenhuma, peça os alimentos disponíveis.
- Consulte `diet_get_consumption_totals` e `garmin_get_daily_activity` para o dia
  local atual. Faça leituras independentes em paralelo quando possível. Totais são
  apenas o consumo registrado; ausência de registros não comprova jejum.
- Mostre gasto total acumulado Garmin efetivamente retornado (por exemplo,
  `totalKilocalories`), sem somar novamente calorias ativas ou de exercícios.
  Não substitua gasto total ausente por calorias ativas.
- Apresente separadamente uma **projeção de gasto até o fim do dia**, identificada
  como estimativa. Escolha o cálculo conforme os dados acessíveis; quando útil,
  consulte dias anteriores com `garmin_get_daily_activity`, seguindo a paginação.
  Informe brevemente a base da projeção e o período usado, sem impor fórmula fixa.
  Evite contar exercícios duas vezes. Sem base defensável, mostre projeção
  indisponível em vez de inventar um valor.
- Horário de consulta não é horário de sincronização. Preserve erros e `partial`;
  diferencie dado ausente, parcial e possivelmente desatualizado. Essas lacunas não
  bloqueiam opções viáveis nem justificam afirmar necessidades calóricas exatas.

## Montar as opções

Ofereça duas ou três opções quando o estoque permitir variedade adequada. Escolha
porções considerando o contexto acessível e mostre seus números para comparação.
Não trate saldo parcial ou projeção como quantidade obrigatória a comer.

- Use apenas ingredientes disponíveis no inventário ou explicitamente confirmados
  pelo usuário no contexto atual. Isso vale também para azeite, sal e temperos,
  inclusive opcionais, molhos e guarnições citados no preparo. Apenas água potável
  pode ser presumida. Não atualize o estoque para acomodar uma sugestão.
- Considere ingredientes básicos, produtos, sobras e preparos prontos. Respeite
  variedade, marca e estado cru/cozido; não presuma que uma sobra tem composição
  conhecida. Presença no estoque não garante quantidade suficiente para a porção.
- Não force três opções semelhantes ou uma refeição inadequada ao pedido para
  preencher a resposta. Se não houver boa opção, informe a limitação e peça
  disponibilidade adicional. Não mude para delivery por iniciativa própria.
- Restrições explicitamente conhecidas na conversa continuam valendo; não invente
  preferências nem acrescente um fluxo de configuração de perfil.

## Calcular os nutrientes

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
Se houver base para estimar uma composição, identifique ingredientes/porções assumidos
e estimativas, usando a ferramenta para calcular os componentes resolvidos. Dados
nutricionais oficiais do prato podem ser apresentados como tal, distinguindo-os de
cálculo por ingrediente. Não peça comida pelo usuário.

## Apresentar

Antes das opções, mostre uma vez o contexto do dia: consumo registrado com calorias,
proteínas, carboidratos, gorduras e fibras do dia, gasto acumulado Garmin e projeção
separada. Use **barras para calorias** (ingestão registrada, gasto acumulado e gasto
projetado identificado como estimativa) e **pizza para nutrientes**. Identifique a
base da pizza: proporção em gramas entre proteínas, carboidratos e gorduras, sem
apresentá-la como distribuição calórica. Mostre fibras em gramas ao lado da pizza,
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
**Ingrediente | Quantidade | kcal | Proteínas (g) | Carboidratos (g) | Gorduras (g) | Fibras (g)**,
com linha **Total da receita**, seguida de um parágrafo curto de preparo. Os totais
devem corresponder à porção apresentada. Arredonde apenas para exibir: kcal inteiras,
nutrientes com uma casa decimal. Explique brevemente diferenças úteis entre opções.
No delivery, adapte o detalhamento ao que está efetivamente disponível.

### Gráfico por receita: como ficaria o dia

Mostre, para **cada receita**, barras empilhadas com **Já registrado no dia** e
**Esta receita**, totalizando o consumo diário simulado. Use um painel de calorias
em **kcal** e outro de proteínas, carboidratos, gorduras e fibras em **g**; não
misture kcal e gramas no mesmo eixo. Inclua valores e legenda. Use as mesmas cores
e escalas entre as opções para permitir comparação.

Cada simulação soma a porção calculada ao **mesmo consumo diário atual**, de forma
independente: escolher a opção 2 não inclui a opção 1. Não subtraia uma refeição já
registrada nem trate a sugestão como consumida. Não invente metas ou percentuais de
meta. Valores desconhecidos não viram zero; mostre apenas contribuições conhecidas
como parciais, sem afirmar um total diário completo. Sem cálculo defensável de um
prato de delivery, explique que sua simulação depende de composição e porção.

Cores fixas em todos os gráficos de nutrientes, inclusive gráficos nativos: **Proteína
`#fc426a`**, **Carboidrato `#428cfc`**, **Gordura `#fcc442`** e **Fibras `#42fc64`**. Em
barras empilhadas, use a cor do nutriente nas duas parcelas: opacidade de 30% para o
restante já registrado e cor sólida com contorno para a refeição ou receita em destaque.
Preserve hachuras para dados parciais.

Use gráficos nativos quando disponíveis. Para imagens reproduzíveis com Python e
Matplotlib no cliente, use [scripts/render_recommendations.py](scripts/render_recommendations.py):

```sh
python scripts/render_recommendations.py recommendations.json output-directory
```

Resolva o caminho a partir desta skill. O contrato JSON está no início do script:
`totals` recebe o retorno real de `diet_get_consumption_totals` (ou null se ausente),
`garmin` recebe gasto real, projeção estimada e sua base, e cada entrada de `recipes`
recebe `name` e `calculation` com o retorno de `diet_calculate_nutrients`.
O script reutiliza campos, formatação e validação numérica do renderizador de
registro de refeições, gera `day.png` e um `recipe-N.png` por opção, sem escrever no
MCP. Mostre `day.png` antes das opções e cada simulação junto de sua receita.
Não copie dados sintéticos de testes para respostas reais. Sem recursos gráficos,
preserve os números e comparações em tabelas e indique a limitação brevemente.

Termine perguntando se a pessoa quer mais opções ou detalhes do preparo de alguma
receita. Sugerir ou escolher uma opção não registra consumo. Esta skill não chama
`diet_record_meal`, `diet_update_meal`, `diet_delete_meal` nem `diet_update_inventory`.
Gerenciamento de estoque e consumo informado pertencem a fluxos separados.
