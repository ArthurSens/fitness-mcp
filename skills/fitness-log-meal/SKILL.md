---
name: fitness-log-meal
description: Obrigatoriamente use essa skill quando o usuário informar que realizou qualquer refeição ou ingeriu qualquer alimento. Registra refeições e cadastra alimentos no Meu Fitness a partir de texto, áudio transcrito, fotos, vídeos e combinações; apresenta nutrientes por item e resumo visual do dia com gasto Garmin quando existem metas vigentes. Também corrige, exclui ou repete refeições quando solicitado. Consulta metas existentes para compor o resumo. Use para consumo informado, não para registrar automaticamente planos ou sugestões de alimentação.
---

# Registro de refeições

Priorize rapidez e apresentação consistente. Interprete o pedido e use as ferramentas
conectadas do Meu Fitness para persistir dados e calcular nutrientes. Não afirme que
registrou algo antes de a ferramenta confirmar. Pesquisa e interpretação de mídia
ocorrem no cliente; o servidor não navega nem reconhece imagens.

## Resolver a refeição

- Aceite texto, áudio transcrito, fotos, vídeos e combinações. Use apenas conteúdo
  efetivamente acessível; se um vídeo não puder ser inspecionado, peça descrição ou
  imagens dos momentos relevantes. Não invente o que a mídia não mostra.
- Diferencie consumo realizado de intenção, receita, exemplo e rótulo isolado.
  Rótulo isolado autoriza cadastrar o alimento, mas não registrar consumo.
- Se imagens ou cenas parecerem repetir o mesmo prato, pergunte se representam
  uma única refeição vista várias vezes ou consumos distintos. Não decida pela contagem
  de imagens e não transforme cada quadro de um vídeo em uma refeição.
- Prefira pesagens legíveis e quantidades informadas. Registre apenas **g ou ml**.
  Converta kg/L explicitamente informados por equivalência exata. Para unidades,
  medidas caseiras ou porções visuais, obtenha ou estime g/ml; apresente a quantidade
  proposta e peça confirmação antes de gravar. Marque `estimated=true` quando houver
  estimativa, mesmo depois da confirmação. Conversões exatas de rótulo não são estimativas.
- Use data/hora explícitas ou já estabelecidas. Na ausência de contexto, use o
  momento atual real no fuso configurado; nunca uma data de exemplo. Envie RFC3339
  com fuso em `occurred_at`. Pergunte quando o contexto indicar consumo passado
  sem permitir determinar uma data coerente.

Reúna dúvidas de quantidade, preparo, variedade e duplicação em uma única mensagem.
Com alimentos e quantidades claros, registre diretamente; não exija confirmação extra.
Com estimativas pendentes, apresente a proposta de toda a refeição e aguarde a resposta.

## Escolher e cadastrar alimentos

1. Busque primeiro com `diet_search_foods`, incluindo preparo e marca quando
   conhecidos. Refine a busca se `refine_query=true`; não interprete a primeira
   página truncada como todos os candidatos. Use os IDs retornados, nunca IDs inventados.
2. Uma única variedade compatível pode ser escolhida automaticamente, informando
   a escolha no resultado. Com várias variedades, priorize a mesma já consumida
   quando houver histórico pertinente, informe a escolha e convide a corrigir.
   Sem histórico suficiente, pergunte. Consulte `diet_list_meals` só no período
   necessário e siga `next_offset`. Não trate preparos distintos como equivalentes.
3. Se faltar alimento natural, pesquise **TBCA → USDA FoodData Central**, consultando
   o registro original e correspondência de preparo/parte comestível. Para produtos
   industrializados, prefira o rótulo apresentado e a fonte oficial do fabricante
   para o produto exato. Veja [fontes e cadastro](references/food-sources.md).
4. Cadastre diretamente com `diet_create_food` após verificar duplicatas. Preserve
   nome, marca, preparo, fonte e a base nutricional real, como 30 g ou 200 ml.
   **Calorias são obrigatórias**; proteínas, carboidratos, lipídios e fibras podem
   ser omitidas/null quando desconhecidas. Zero só representa um zero informado.
   Não derive kcal obrigatoriamente dos macros, nem some fibras novamente aos carboidratos.
   Se a fonte informar saturados/insaturados, preserve-os nos campos opcionais
   `saturated_fat_g`/`unsaturated_fat_g`. Não deduza insaturados por diferença
   entre total e saturados; ausência dessas frações não impede o cadastro.
5. Se a fonte for ilegível/incompleta, tente a fonte oficial; pergunte apenas o que
   continuar impedindo identificar o produto ou obter calorias e base. Para um
   produto cujo rótulo faça sentido, peça foto. Sem calorias confiáveis, não cadastre
   nem registre o item. Não invente composição; mantenha a proposta pendente em vez
   de omitir silenciosamente o item e declarar a refeição inteira registrada.

Não confunda g com ml. Prefira a base na unidade do consumo. Conversão entre essas
unidades exige densidade conhecida para aquele alimento/preparo e origem documentada;
se a equivalência for estimada, peça confirmação e identifique a estimativa. Se não
houver equivalência defensável, peça quantidade na unidade conhecida.

## Persistir, corrigir e repetir

Veja [contratos das ferramentas](references/tool-contracts.md) ao montar payloads.
Use `diet_record_meal` com os itens resolvidos. A ferramenta calcula os nutrientes;
use o retorno como fonte dos números apresentados.

- Gere uma `idempotency_key` por criação lógica. Em retry, reutilize exatamente
  a mesma chave e argumentos. Não gere uma nova chave para contornar erro ou timeout.
  Diante de resultado incerto, confira os registros antes de iniciar outra operação.
- Correção e exclusão só mediante pedido explícito. Identifique a refeição com
  `diet_list_meals`; pergunte se houver ambiguidade. Use ID e `expected_version`
  atuais em `diet_update_meal` ou `diet_delete_meal`. Conflito exige reler e reconciliar,
  não sobrescrever automaticamente. Alterar apenas horário/notas deve omitir `items`
  para preservar o snapshot. Substituir `items` exige a lista completa e recalcula
  com o catálogo atual; preserve os demais itens pretendidos pelo usuário.
- “O mesmo café de ontem” pede **um novo consumo**, com nova chave e novo horário.
  Busque a refeição de referência e esclareça ambiguidades. Reutilize alimentos e
  quantidades identificados, preserve a marcação de estimativa e informe-a; não
  repita a pergunta sobre uma quantidade já explicitamente escolhida para repetição.
  O novo registro usa o catálogo atual; não prometa valores idênticos ao snapshot antigo.
- Se um rótulo divergir de um cadastro existente, não crie duplicata nem sobrescreva
  automaticamente: resolva versão/produto e peça correção explícita quando necessária.

## Metas

Após uma escrita alimentar, consulte `diet_get_goals` para cada dia afetado e leia
[metas e peso Garmin](references/goals.md). Regras por kg usam
`garmin_get_body_measurements`. Esta skill só consulta metas para compor o resumo:
nunca cria, altera ou exclui metas e não chama `diet_update_goals`, mesmo se a
conversa incluir um pedido de alteração. Gerenciamento de metas fica fora desta
skill. Falhas de leitura não desfazem uma escrita alimentar concluída.

## Escolher a apresentação após consultar metas

Qualquer meta vigente, inclusive somente de micronutriente ou fibra, ativa a
apresentação nutricional abaixo. A existência de metas é independente de conseguir
resolver seus valores por kg: peso indisponível não desativa a apresentação.

Com consulta bem-sucedida e `goals={}`, confirme apenas a operação, alimentos,
quantidades, data/hora e estimativas ou escolhas relevantes. Em exclusão, confirme
somente a remoção. Não apresente calorias, macros, micronutrientes, saldo, tabelas
nutricionais ou gráficos. Não consulte totais de consumo, atividade ou peso Garmin
para compor essa resposta e não execute renderizadores. O registro continua usando
o mesmo catálogo, quantidades e cálculo/armazenamento de nutrientes pelas ferramentas;
as exigências de identificação e confirmação de estimativas permanecem.

Se a consulta de metas falhar, confirme a operação concluída e avise brevemente que
não foi possível consultar as metas. Não afirme que não existem metas. Continue sem
resumo nutricional, consultas complementares ou gráficos.

As seções restantes de resposta e visualização aplicam-se quando há metas vigentes,
para cada dia afetado. Sem metas, encerre após a confirmação simples acima.

## Resposta após sucesso (com metas)

1. Confirme brevemente a operação e a data/hora. Apresente uma tabela, nesta ordem:
   **Alimento | Quantidade | kcal | Proteínas (g) | Carboidratos (g) | Lipídios (g) | Fibras (g)**,
   incluindo a linha **Total da refeição**. A coluna **Lipídios** soma
   `saturated_fat_g` e `unsaturated_fat_g` apenas para apresentação. Se uma classe
   estiver ausente/parcial, mostre a soma conhecida como **parcial**; se ambas
   estiverem ausentes, mostre **não informado**. Use as calorias retornadas pela ferramenta.
   Mantenha quantidades em g/ml, kcal inteiras
   e nutrientes com uma casa decimal; arredonde só para exibir. Identifique estimativas
   e escolhas automáticas sem parágrafos extensos.
2. Consulte automaticamente `diet_get_consumption_totals` e
   `garmin_get_daily_activity` para a **mesma data local da refeição**, após a escrita.
   Faça leituras independentes em paralelo quando disponível. Em exclusões, mostre
   o dia atualizado sem chamar os itens excluídos de nova ingestão. Se uma correção
   mover a refeição de dia, atualize os dois dias afetados e identifique cada um.
3. Mostre calorias, proteínas, carboidratos, lipídios e fibras **registrados no dia**,
   incluindo a refeição uma única vez. Use o total informado pela ferramenta, não
   uma soma da primeira página de refeições. `null` significa **não informado**;
   `partial_nutrients` marca somas de contribuições conhecidas como **parciais**.
4. Do Garmin, use o gasto **total diário** explicitamente retornado (como
   `totalKilocalories`); não adicione calorias ativas/atividades a um total que já as
   inclui. Não substitua gasto total por calorias ativas nem estime um gasto ausente.
   Leia os erros e `partial`; ausência/falha não equivale a zero. O payload Garmin é
   preservado: use campos efetivamente presentes, sem inventar sincronização.
5. Exiba **saldo parcial = ingestão registrada − gasto total Garmin**. Positivo:
   ingestão registrada acima do gasto informado; negativo: abaixo. Nunca conclua um
   déficit/superávit definitivo a partir desse saldo. Indique que depende das refeições
   registradas e da sincronização do celular com o Garmin Connect. Diferencie horário
   da consulta de última sincronização; se esta não vier nos dados, diga não informada.
   Se faltar Garmin, conclua o registro e mostre gasto/saldo indisponíveis. Se falhar
   a consulta de totais, mostre a refeição confirmada e a lacuna, sem desfazer/repetir a escrita.

## Gráficos consistentes

Combine a tabela com os gráficos de calorias, macros e fibras, mais um painel com
todas as metas existentes, com textos breves e valores diretos:

- **Calorias do dia:** barras horizontais com mesma escala e origem zero, comparando
  ingestão registrada e gasto Garmin. Destaque o saldo parcial em texto; cores neutras,
  sem classificar déficit/superávit como bom ou ruim.
- **Macros e fibras do dia:** uma barra horizontal empilhada para cada nutriente,
  em gramas, separando **Outras refeições do dia** e **Nesta refeição**. Mostre o total
  de cada nutriente. Em **Lipídios**, use uma única barra cuja extensão soma as
  contribuições conhecidas de saturados e insaturados; empilhe as classes nos dois
  tons de amarelo definidos abaixo para mostrar a composição. Se uma classe
  estiver ausente/parcial, identifique a soma como parcial, sem sugerir proporção
  completa. Não misture kcal e gramas na mesma escala, não invente metas.
  Em exclusões, mostre só totais atualizados, sem destacar a refeição removida.

Acrescente **um único painel com todas as metas**, com uma linha por nutriente.
Use percentuais da referência no eixo comum e valores/unidades originais nos
rótulos. Identifique alvo, mínimo, máximo ou faixa; em faixas, 100% é o limite
superior e o intervalo fica sombreado. Micronutrientes entram somente quando têm
metas. Preserve fórmulas, peso/data Garmin e marcação de dados parciais. Meta zero
ou sem peso não permite percentual: apresente os valores ou a fórmula disponíveis.

Cores fixas em todos os gráficos de nutrientes, inclusive gráficos nativos: **Proteína
`#fc426a`**, **Carboidrato `#428cfc`**, **Lipídios saturados `#fcc442`**, **Lipídios insaturados `#f5da83`** e **Fibras `#42fc64`**. Em
barras empilhadas, use a cor do nutriente nas duas parcelas: opacidade de 30% para o
restante já registrado e cor sólida com contorno para a refeição ou receita em destaque.
Preserve hachuras para dados parciais.

Use gráficos nativos quando disponíveis. Para gerar uma imagem reproduzível em um
ambiente com Python e Matplotlib, use `scripts/render_summary.py` com os retornos
reais; veja o contrato e o comando no início do script. Não copie os dados fictícios
de exemplos para uma resposta real. Mostre a imagem no chat junto da tabela.
Não dependa de outro plugin/skill para completar o registro. Sem recursos gráficos,
preserve o conteúdo em tabela e texto conciso.

Nunca desenhe desconhecido como zero ou invente uma parcela por subtração de totais
parciais. Quando uma decomposição não puder ser calculada, mostre só o total conhecido
com marcação **parcial**, ou **não informado**. Não transforme falha de gráfico em
falha do registro. Não acrescente aconselhamento alimentar, sono ou recuperação sem pedido.
