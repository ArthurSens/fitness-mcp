# Metas diárias e peso Garmin

Consulte `diet_get_goals` com `date` igual ao dia local avaliado. `goals={}` é
uma consulta bem-sucedida sem metas; falha, ferramenta ausente ou resposta inválida
significa metas indisponíveis, não ausência de metas. Continue o fluxo com essa lacuna, sem afirmar ausência de metas.

Qualquer meta vigente ativa a apresentação nutricional nas skills de registro e
recomendação, inclusive metas somente de micronutrientes. Sem metas, elas entregam
confirmação ou sugestões simples, sem números nutricionais, gráficos ou consultas
complementares de consumo e Garmin. Se a leitura falhar, continuam nesse formato
simples e avisam que as metas não puderam ser consultadas. Os contratos de peso e
visualização abaixo aplicam-se à apresentação com metas.

A chave fat_g nas metas representa a soma de saturados e insaturados da apresentação,
com cobertura parcial se qualquer classe estiver ausente/parcial. Ela não é um campo
nutricional armazenado no catálogo. As demais chaves são nutrientes do diário e carregam sua unidade (kcal, g, mg ou ug).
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
visíveis. Todas as metas ficam em um único painel, com percentuais da referência
no eixo e valores/unidades originais nos rótulos. Em faixas, o limite superior
representa 100%; identifique mínimo/máximo sem sugerir que exceder é melhor.
Sem peso ou com referência zero, não calcule percentual. Hachuras indicam
contribuições parciais; não classifique seu percentual como progresso definitivo.
Esta referência é somente de leitura; as skills de refeições e receitas não
criam, alteram nem excluem metas.
Informe em texto se as metas ou o peso estão indisponíveis. Sem meta não desenhe
um alvo. `null` não é zero; `partial_nutrients` não permite afirmar que a meta não
foi atingida nem indicar uma quantidade exata que falta consumir. O diário cobre
somente consumo registrado. Não diagnostique deficiência nem prescreva suplementos.
