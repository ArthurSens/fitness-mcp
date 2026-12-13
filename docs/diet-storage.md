# Catálogo privado e migração manual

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
- `FoodsFile` é importado somente durante criação ou migração. Na abertura, esse
  campo não acrescenta dados nem precisa continuar apontando para um arquivo.
  Alterações posteriores no JSON não modificam o catálogo já persistido.

Falhas de criação podem deixar um arquivo incompleto reservado no destino.
Ele não é servido nem sobrescrito por uma nova tentativa. O responsável pelo
provisionamento deve investigar e reparar esse estado; a biblioteca não apaga
arquivos automaticamente. Criação, cadastro de contas e autorização são tarefas
separadas: não há identidade ou seleção de conta dentro da biblioteca.

## Migrar explicitamente um banco anterior

A inicialização comum recusa schemas v1–v5 com uma mensagem para executar a
migração. O comando abaixo modifica apenas o banco alimentar indicado; não
acessa Garmin. Ele não é executado automaticamente pelo servidor.

1. Pare o MCP e todos os outros processos que usam o banco.
2. Faça um backup consistente, usando o backup do SQLite ou fechando todas as
   conexões antes de copiar o arquivo. Não copie só o `.sqlite` enquanto houver
   escritas em WAL; dados confirmados podem estar nos arquivos auxiliares.
3. Use a mesma configuração de caminho e de catálogo adicional do ambiente antigo:

   ```sh
   ./bin/fitness-mcp --env-file /caminho/local.env diet migrate
   ./bin/fitness-mcp --env-file /caminho/local.env doctor
   ```

   Ou configure explicitamente `DIET_DB_PATH`, `FITNESS_TIMEZONE` e, se utilizado
   antes, `DIET_FOODS_FILE`. Sem configuração, o comando usa os padrões do CLI.

4. Confira a contagem de alimentos e os registros antes de voltar a servir.

A API equivalente é `diet.Migrate(ctx, cfg)`. A transação preserva alimentos
personalizados, suas versões e hashes de operações, refeições e seus nutrientes,
inventários e replays. Importa a referência e aplica as migrações estruturais
pendentes. Conflitos de IDs ou falhas abortam toda a transação; nenhum alimento
existente é sobrescrito para forçar uma migração. Um arquivo ausente não é criado.
Repetir uma migração concluída apenas valida o banco atual, sem nova carga.

Schemas antigos não tinham todas as colunas de validade e utensílios. As mesmas
migrações estruturais anteriores são aplicadas, preservando os valores e replays
existentes, com campos novos vazios quando desconhecidos.

## Backup, restauração e retorno à versão anterior

Inclua todo o SQLite e use um procedimento consistente com WAL. O backup contém
o catálogo editável e a referência original, com edição, fontes, versões e
marcadores de nutrientes ausentes. Restaure com os consumidores parados e abra
com `diet.Open`: não chame Create nem importe outra vez a TACO.

Uma versão anterior do executável não aceita o schema v6. Para voltar a ela,
restaure o backup feito antes da migração, com os processos parados. Não diminua
`schema_version` manualmente. Nenhuma migração de banco pessoal é realizada pelos
testes: eles usam SQLite temporário e alimentos sintéticos ou a referência pública.
