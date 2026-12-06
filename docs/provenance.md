# Origem e atribuições

Implementação inicial em 06/12/2026.

## Projetos ArthurSens

- `diet-box-mcp`, baseline `739ea5ac9942d9d4217269e3d586a2a87f4a43fd`:
  núcleo Go de catálogo, domínio, serviços, SQLite e testes, incluindo melhorias
  locais de cadastro/correção de alimentos ainda não commitadas no repositório de
  origem. Os imports foram movidos para `internal/diet/`; a integração Dietbox
  não foi importada. O schema alimentar SQLite é compatível.
- `garmin-mcp`, commit `7c8fe3542cc3bb0872163b64ec5d0c0a145b5327`:
  contratos das 16 ferramentas, schemas de entrada e comportamentos de paginação,
  falhas parciais e journal de escritas foram portados de Python para Go.

Não foram importados credenciais, sessões, refeições pessoais ou bancos de execução.
Os projetos anteriores não foram alterados. O histórico Git completo não foi unido;
estes commits identificam as bases de origem.

## Dependências e código adaptado

- Cliente Garmin: [barnes-c/go-garminconnect v1.1.2](https://github.com/barnes-c/go-garminconnect/tree/v1.1.2),
  Apache-2.0, fixado em `go.mod` e `go.sum`. Usado para autenticação, renovação,
  criação/agendamento/exclusão de treinos, peso e upload de arquivos FIT.
- `internal/garmin/fitenc/encoder.go` adaptado de
  [ndeloof/go-garmin, commit da7e4a2f48832d66038c67a1a4eaaecdd0173c4a](https://github.com/ndeloof/go-garmin/blob/da7e4a2f48832d66038c67a1a4eaaecdd0173c4a/internal/fitenc/encoder.go),
  Apache-2.0. Alteração local: valores opcionais são ponteiros para preservar
  zeros explícitos sem inventar valores desconhecidos. Isso não inclui outro
  cliente Garmin nem cria uma dependência do servidor MCP desse projeto.
  Cópia da licença em [LICENSE-APACHE-2.0](LICENSE-APACHE-2.0).
- `internal/garmin/assets/exercises.json` extraído do catálogo de
  [python-garminconnect 0.3.21](https://github.com/cyberjunky/python-garminconnect),
  Copyright (c) 2020-2026 Ron Klinkien, licença MIT preservada em
  [LICENSE-PYTHON-GARMINCONNECT](LICENSE-PYTHON-GARMINCONNECT).
  A biblioteca Python não é dependência de execução ou de build.
- Composição nutricional TACO: atribuição e transformações em
  [nutrition-data.md](nutrition-data.md). O catálogo é incorporado ao binário.

As demais dependências Go estão identificadas e fixadas em `go.mod`/`go.sum`.

## Compatibilidade Garmin

Leituras preservam JSON original por caminhos internos fixos. Isso evita perder
campos que ainda não estejam presentes nos structs tipados da Barnes e mantém
a paginação de atividades na origem. Em HTTP 401, a rotação de tokens é delegada
à biblioteca; não há implementação própria do fluxo OAuth.

O formato de sessão da Barnes difere do Python. O journal Go usa fingerprint
próprio e não interpreta fingerprints/journals Python. A mudança de servidor exige
novo login ou importação explícita da sessão DI e revisão das operações pendentes,
conforme README. O conversor é Go, offline e testa apenas credenciais fictícias.

Testes automatizados não usam conta Garmin real. Endpoint implementado e teste
simulado aprovado não comprovam suporte na conta/dispositivo do usuário.
