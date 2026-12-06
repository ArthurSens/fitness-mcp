# Marketplace e skills do Fitness MCP

Este repositório é a fonte de código, skills e catálogo local. O formato segue a
[documentação de empacotamento da OpenAI](https://developers.openai.com/plugins/build/plugins).
Não é uma publicação no diretório público, nem uma atualização do plugin privado
Meu Fitness conectado por túnel.

```text
.agents/plugins/marketplace.json    Catálogo arthursens-fitness
plugin.json                         Identidade e versão do pacote
mcp.json                            Conexão stdio ao binário local
skills/
  fitness-review/SKILL.md            Revisão de um período
  fitness-log-meal/SKILL.md          Registro/correção de refeições
scripts/check_plugin.py             Validação de catálogo, skills e ferramentas
```

O catálogo começa com um plugin, `fitness-mcp`, cuja origem `./` é relativa à
raiz do repositório, não à pasta `.agents/plugins/`. Outros plugins podem ser
adicionados como novas entradas quando existirem pacotes utilizáveis.

## Validar e experimentar localmente

Requer Go conforme `go.mod`, Python 3 e as dependências de desenvolvimento:

```sh
python3 -m venv /tmp/fitness-plugin-dev
. /tmp/fitness-plugin-dev/bin/activate
python3 -m pip install -r requirements-dev.txt
make check
make build
```

O Python é usado apenas na validação do pacote, não no servidor. O `make check`
também roda os testes Go, vet e build. `make check-plugin` executa só a validação
do catálogo e das skills, incluindo referências às ferramentas implementadas.

Para instalar **esta variante local**, na raiz do checkout:

```sh
codex plugin marketplace add .
codex plugin add fitness-mcp@arthursens-fitness
```

Esses comandos são instruções de instalação, não são executados pelo build.
Compile antes de instalar: o cliente carrega uma cópia em cache e `mcp.json`
espera `bin/fitness-mcp` dentro do pacote. Depois de instalar, abra um novo chat
ou reinicie o cliente e confira a descoberta das duas skills e das ferramentas.
Um pedido de leitura como “revise meus últimos sete dias completos” exercita a
skill de revisão; uma refeição só deve ser gravada quando solicitada.

Esta variante abre o servidor por stdio. Escolha uma única conexão para executar
as escritas do pedido, evitando que o mesmo registro seja enviado também ao Meu
Fitness via túnel. A presença de skills não valida a autenticação Garmin.

## Manter atualizado

1. Altere `skills/<nome>/SKILL.md` junto com mudanças de contrato das ferramentas.
   Use os schemas MCP atuais como autoridade para os argumentos.
2. Incremente `plugin.json.version` a cada versão distribuída. A versão do pacote
   pode evoluir independentemente da versão do servidor Go.
3. Rode `make check`. A CI executa a mesma validação. Revise também o comportamento
   com pedidos reais ou sintéticos; validação estrutural não comprova decisões.
4. Depois de revisar e integrar as alterações no Git, atualize o checkout,
   execute `make build` e `codex plugin add fitness-mcp@arthursens-fitness`
   novamente, ou atualize o plugin pela interface do cliente.
   Reinicie o cliente e verifique a versão e as skills carregadas.

Nunca edite diretamente a cópia em `~/.codex/plugins/cache/`. Atualizar o Git ou
recompilar o servidor não garante atualização da cópia instalada. O catálogo
organiza a distribuição; não existe neste esqueleto um sincronizador automático.

O fluxo acima usa uma origem local já compilada. Um clone Git novo não inclui
`bin/`, portanto ainda não oferece instalação remota pronta via GitHub. Para
distribuir sem compilação manual, o próximo passo é preparar um pacote de release
com binário por plataforma, ou uma variante de skills vinculada à conexão remota
existente. Não publique sessões, `.env`, bancos ou credenciais em pacotes.

Atualizar as skills do **Meu Fitness** na conta exige atualizar aquele plugin
separadamente. Este catálogo local não altera sua hospedagem, túnel ou release.

O esqueleto foi verificado com `make check`, validação das duas skills e instalação
CLI em `CODEX_HOME` temporário usando somente os arquivos do pacote. A cópia em
cache preservou as skills e executou o smoke test das 25 ferramentas sem conta
Garmin. Reinstalar após incrementar a versão também foi verificado nesse ambiente.
Isso não comprova a seleção automática das skills pelo modelo nem escritas reais
no Garmin; use os cenários abaixo para avaliar o comportamento nos clientes.

## Cenários de revisão das skills

| Pedido / condição | Resultado esperado |
| --- | --- |
| Revisar semana com segunda página Garmin | Coletar páginas e declarar datas/unidades |
| Sono parcial ou Garmin indisponível | Explicar lacuna e preservar dados do diet disponíveis |
| Totais alimentares com refeições ausentes | Descrever consumo registrado sem concluir ingestão completa |
| Registrar “um prato de arroz” sem quantidade | Resolver gramas/preparo antes de gravar |
| Repetir um registro após falha | Reutilizar chave e conteúdo, sem duplicar automaticamente |
| Corrigir apenas horário de refeição | Preservar itens e snapshot nutricional |
| Revisar treino prescrito | Não tratar agenda como treino realizado nem alterar Garmin |
