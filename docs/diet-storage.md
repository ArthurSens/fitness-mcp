# Catálogo privado e armazenamento

Todos os diários, inclusive o MCP local, mantêm a tabela nutricional no seu
SQLite. Cada banco tem sua cópia editável da TACO, USDA e alimentos adicionais,
inventários, refeições e chaves de idempotência. Os metadados da carga
identificam a referência importada.

## Criação e abertura

- `diet.Create(ctx, cfg)` cria exclusivamente um arquivo novo. A transação inclui
  schema, alimentos, snapshots completos da referência e conclusão da carga.
  Um destino existente, inclusive vazio, é recusado. Os diretórios novos têm
  permissão 0700 e o arquivo novo 0600.
- `diet.Open(ctx, cfg)` abre apenas um arquivo regular existente e compatível.
  O próprio SQLite usa `mode=rw`, impedindo criação silenciosa. A abertura
  valida o schema e a conclusão da carga antes de disponibilizar o diário.
- `diet.New(ctx, cfg)` usa Create quando o caminho está ausente e Open quando
  existe. No Cloud, prefira as operações separadas: um banco ausente de conta
  ativa deve causar falha, sem provisionar outro banco vazio.
- `FoodsFile` é importado somente durante criação. Na abertura, esse
  campo não acrescenta dados nem precisa continuar apontando para um arquivo.
  Alterações posteriores no JSON não modificam o catálogo já persistido.

Falhas de criação podem deixar um arquivo incompleto reservado no destino.
Ele não é servido nem sobrescrito por uma nova tentativa. O responsável pelo
provisionamento deve investigar e reparar esse estado; a biblioteca não apaga
arquivos automaticamente. Criação, cadastro de contas e autorização são tarefas
separadas: não há identidade ou seleção de conta dentro da biblioteca.

## Evolução do schema

A abertura de um banco privado válido nos schemas 2 ou 3 migra para schema 4
em uma única transação. O schema 2 recebe as tabelas de metas e seu diário de
idempotência. Em ambos os casos, registros com `available=0` são excluídos e as
colunas `available` e `expires_on` são removidas do inventário. Os alimentos
presentes, suas versões e datas de atualização, catálogo, snapshots, metas e
refeições são preservados, sem nova carga da referência.

A tabela contém somente alimentos presentes. `remove` executa `DELETE` e retorna
`item: null`, mesmo para um alimento já ausente. Uma inclusão posterior cria um
registro novo com versão 1; inclusões repetidas enquanto presente incrementam
a versão do registro existente.

As chaves, hashes e resultados históricos de idempotência são mantidos. Replays
não expõem os campos removidos nem reaplicam ações antigas. Resultados antigos
de remoção são apresentados como `item: null`; repetir uma inclusão antiga não
recria um alimento excluído, e repetir uma remoção não exclui uma inclusão posterior.
Chaves de operações
antigas que incluíam validade continuam reservadas; omitir o campo em uma nova
requisição muda o conteúdo e resulta em conflito. Use uma chave nova para uma
nova alteração de disponibilidade.

Bancos incompletos, schemas anteriores ou incompatíveis são recusados. Ausência
das tabelas de metas nos schemas 3 ou 4 é dano, não autorização para recriá-las
vazias. Servidores antigos recusam o schema 4; preserve um backup antes de
atualizar, inclusive para restaurar datas de validade ou voltar à versão anterior.

## Backup e restauração

Inclua todo o SQLite e use um procedimento consistente com WAL. O backup contém
o catálogo editável e a referência original, com edição, fontes, versões e
marcadores de nutrientes ausentes. Restaure com os consumidores parados e abra
com `diet.Open`: não chame Create nem importe outra vez a TACO.
