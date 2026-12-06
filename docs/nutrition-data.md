# Dados nutricionais

Fonte: **Tabela Brasileira de Composição de Alimentos (TACO), 4ª edição revisada e ampliada. NEPA/Unicamp, Campinas, 2011.**

- Publicação oficial: https://nepa.unicamp.br/publicacoes/
- Excel indicado pela publicação: https://www.nepa.unicamp.br/arquivo/uploads/taco-4a-edicao/taco-4a-edicao-2/
- PDF oficial: https://nepa.unicamp.br/wp-content/uploads/sites/27/2023/10/taco_4_edicao_ampliada_e_revisada.pdf
- SHA-256 do Excel: `a66b8ec528daeabc63bc2b015fc9bd8c6d76b941c2fc0ed93a4311d449302d14`.

A publicação permite reprodução total ou parcial desde que a fonte seja citada. Esta atribuição cobre o subconjunto de composição nutricional distribuído em `internal/diet/catalog/foods.json`. O catálogo não é uma base criada pelo autor deste MCP.

## Importação

O arquivo fornecido como quarta edição contém uma aba nomeada `CMVCol taco3`. Foram importadas as 597 linhas com código numérico e descrição, usando as colunas de kcal, proteína, carboidratos, lipídios e fibra alimentar. IDs são `taco:` seguidos do código original, sem renumeração por ordem de busca.

O importador verifica o hash do Excel antes da leitura. Para reproduzir, baixe o arquivo oficial, instale `openpyxl` em um ambiente Python isolado e execute:

```sh
python scripts/import_taco.py /caminho/taco.xlsx
go test ./internal/diet/catalog
```

O Excel não é incluído no Git. O JSON gerado é incorporado ao executável para cálculos offline.

Os números usam a precisão publicada: kcal inteiras e gramas com uma casa decimal. Quatro resíduos negativos de carboidrato por diferença, menores que 0,05 g em magnitude, arredondam para zero nessa precisão: códigos 288, 322, 337 e 400.

- `Tr` é zero aproximado, com marcador `trace_nutrients`.
- `NA` (não aplicável) tem contribuição zero, com marcador `not_applicable_nutrients`. Não é classificado como zero analítico medido.
- Ausentes, `*` e outros marcadores de indisponibilidade previstos permanecem `null`. Um formato ou marcador novo interrompe a importação.

A energia vem da coluna kcal. Fibras não são somadas novamente ao carboidrato e não se calcula energia a partir da soma dos macros.

O catálogo opcional adicional permite produtos de marca e suplementos com IDs `custom:`. Cada alimento deve ter `id`, `name`, `group` opcional e `per_100g` com os cinco valores numéricos não negativos. O modelo escolhe preparo e quantidade em gramas comestíveis. A precisão aritmética não transforma uma quantidade estimada em medição.

## Alimentos cadastrados pelo MCP

`diet_create_food` e `diet_update_food` persistem alimentos personalizados no SQLite local, separados da TACO e do arquivo adicional. Cada cadastro tem ID `custom:<uuid>`, versão, origem textual dos valores, datas e os cinco nutrientes por 100 g. A busca e o cálculo combinam todas as fontes a cada chamada, sem reiniciar. Esses valores não herdam a atribuição à TACO. Não há integração externa de busca/importação nesta versão.

A correção exige a versão atual e não modifica refeições salvas. Um recálculo explícito dos itens de uma refeição usa o cadastro atual. Dados ausentes são recusados no cadastro; zero deve ser fornecido explicitamente quando conhecido.
