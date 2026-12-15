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

## Evolução das metas

A abertura de um banco privado válido no schema 2 acrescenta somente as tabelas
de metas e seu diário de idempotência, em transação, atualizando para schema 3.
Catálogo, snapshots, inventários, refeições e suas chaves são preservados.
Bancos incompletos, schemas anteriores ou incompatíveis são recusados. Ausência
das tabelas de metas em schema 3 é dano, não autorização para recriá-las vazias.
Servidores antigos recusam o schema 3; preserve um backup antes de atualizar.

## Backup e restauração

Inclua todo o SQLite e use um procedimento consistente com WAL. O backup contém
o catálogo editável e a referência original, com edição, fontes, versões e
marcadores de nutrientes ausentes. Restaure com os consumidores parados e abra
com `diet.Open`: não chame Create nem importe outra vez a TACO.
