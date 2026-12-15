# Metas diárias e peso Garmin

Consulte `diet_get_goals` com `date` igual ao dia local avaliado. `goals={}` é
uma consulta bem-sucedida sem metas; falha, ferramenta ausente ou resposta inválida
significa metas indisponíveis, não ausência de metas. Continue o fluxo com essa lacuna.

A chave fat_g nas metas representa a soma de saturados e insaturados da apresentação,
com cobertura parcial se qualquer classe estiver ausente/parcial. Ela não é um campo
nutricional armazenado no catálogo. As demais chaves são nutrientes do diário e carrega sua unidade (kcal, g, mg ou ug).
`basis=daily` usa `value` por dia; `basis=per_kg` multiplica `value` pelo peso em kg.
`criterion` é `target`, `minimum`, `maximum` ou `range`; no último, `value` e
`max_value` são os limites inferior e superior, ambos multiplicados pelo peso.
Não deduza metas de nutrientes ausentes, nem frações lipídicas a partir do total.

Se houver regra per_kg, consulte `garmin_get_body_measurements` até o dia avaliado.
Comece pelos últimos 90 dias, siga `next_start_date` até null mantendo end_date e
escolha a medição de peso mais recente por data/hora, nunca média do período nem
peso posterior ao dia. Se não houver, amplie a busca em intervalos anteriores
quando viável; sem peso encontrado, informe o período pesquisado e mantenha a
fórmula sem valor diário calculado. Falha/paginação incompleta impede afirmar que
uma pesagem é a mais recente: mostre cálculo indisponível. Confirme a unidade do
campo Garmin; converta gramas para kg quando essa for a unidade. Nunca presuma kg
pelo valor. Em empate com pesos diferentes sem ordem confiável, peça esclarecimento.
Mostre peso, data e origem usados, inclusive quando a medição for antiga; não
invente um limite clínico de validade. Essa consulta é leitura, não altera metas.

Para os renderizadores, acrescente ao payload:
- `goals`: retorno integral de diet_get_goals daquele dia; null se consulta falhou.
- `weight`: `{"weight_kg": <peso convertido>, "date": "YYYY-MM-DD", "source": "garmin"}`,
  derivado da medição selecionada; null se indisponível. Não envie peso manual.

Os scripts resolvem as fórmulas, exibem referência por nutriente e acrescentam
micronutrientes somente quando têm metas. Macros e fibras continuam sempre
visíveis. Cada painel de meta tem unidade própria; não misture g, mg e µg.
Informe em texto se as metas ou o peso estão indisponíveis. Sem meta não desenhe
um alvo. `null` não é zero; `partial_nutrients` não permite afirmar que a meta não
foi atingida nem indicar uma quantidade exata que falta consumir. O diário cobre
somente consumo registrado. Não diagnostique deficiência nem prescreva suplementos.

## Alterar metas por pedido explícito

Um pedido de consulta ou recomendação não autoriza alterar metas. Para definir,
corrigir ou remover, consulte primeiro diet_get_goals e use `version` em
`expected_version` de `diet_update_goals`, com nova `idempotency_key`,
`effective_from` e `goals` contendo o conjunto COMPLETO desejado. Preserve as
regras não alteradas; para recuperar o conjunto de uma vigência futura ou passada,
consulte também essa data. Objeto vazio encerra todas as metas nessa data.
Campos omitidos no conjunto removem aquela meta. `source` é origem declarada;
não use inferências como se fossem instrução profissional.

Pergunte somente se unidade, fórmula, critério, vigência ou intenção de alteração
forem ambíguos. Para pedido com efeito imediato, use hoje no fuso configurado.
Pedido de valor fixo sem indicação de mínimo/máximo usa `criterion=target`.
Não converta uma fórmula por kg em valor fixo salvo. O histórico é preservado;
um conjunto vale até a próxima vigência e a última revisão vence na mesma data.
`version` é revisão global; `plan_version` é a revisão do conjunto vigente na data.

Retry usa a MESMA chave e argumentos; retorna o resultado original, sem reaplicar.
Conflito de versão exige reler e reconciliar. Confirme apenas escritas concluídas.
Alterar metas não registra refeição, não altera inventário e não escreve no Garmin.
