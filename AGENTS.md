# fitness-mcp

Um servidor MCP Go com módulos internos Garmin e diet. Não adicionar gateways,
processos Python ou integração Dietbox. Use a biblioteca Barnes fixada no go.mod.
Registre ferramentas com prefixos garmin_ e diet_. Preserve paginação, origem,
unidades, resultados parciais e idempotência de escritas. Skills ficam em skills/
quando solicitadas; ferramentas executam operações e não interpretam prescrições.

Verificação: `make check`. Testes não devem usar credenciais ou conta Garmin real.
Não copiar sessões, refeições pessoais ou arquivos .env dos projetos de origem.
