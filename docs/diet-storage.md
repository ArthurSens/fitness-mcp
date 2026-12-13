# Catálogo privado e armazenamento

Todos os diários, inclusive o MCP local, mantêm a tabela nutricional no seu
SQLite. Não há flag de catálogo legado ou privado. Cada banco tem sua cópia
editável da TACO, alimentos adicionais, inventários, refeições e chaves de
idempotência. Os metadados da carga descrevem a referência, não um modo de uso.

## Criação e abertura

- `diet.Create(ctx, cfg)` cria exclusivamente um arquivo novo. A transação inclui
  schema v6, alimentos, snapshots completos da referência e conclusão da carga.
  Um destino existente, inclusive vazio, é recusado. Os diretórios novos têm
  permissão 0700 e o arquivo novo 0600.
- `diet.Open(ctx, cfg)` abre apenas um arquivo regular existente e compatível.
  O próprio SQLite usa `mode=rw`, impedindo criação silenciosa. Bancos antigos,
  incompletos, futuros ou com tabelas essenciais ausentes são recusados.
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

## Bancos anteriores

Schemas v1–v5 são recusados sem alterações. Esta versão não oferece comando,
API ou conversão automática de bancos antigos. Uma eventual conversão manual
será tratada separadamente, fora do servidor, preservando uma cópia consistente
dos dados anteriores. Não altere apenas `schema_version` para tentar abri-los:
o catálogo completo e seus metadados ainda não existem nesses bancos.

## Backup, restauração e retorno à versão anterior

Inclua todo o SQLite e use um procedimento consistente com WAL. O backup contém
o catálogo editável e a referência original, com edição, fontes, versões e
marcadores de nutrientes ausentes. Restaure com os consumidores parados e abra
com `diet.Open`: não chame Create nem importe outra vez a TACO.

Uma versão anterior do executável não aceita o schema v6. Para voltar a ela,
restaure um backup compatível com ela, com os processos parados. Não diminua
`schema_version` manualmente. Nenhum banco pessoal é alterado pelos testes:
eles usam SQLite temporário e alimentos sintéticos ou a referência pública.
