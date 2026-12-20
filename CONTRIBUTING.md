# Contributing

1. Read [docs/development.md](docs/development.md) and the architecture in `design/architecture/`.
2. Before opening a pull request: `npm run check`, then `npm run stack:verify` when the change touches the behaviour of
   the deployer.
3. Everything is written in English: code, comments, commits, documentation and `design/`.
4. Commits follow [Conventional Commits](https://www.conventionalcommits.org/).
5. A comment says *why* (a constraint, a non-obvious choice), never what the code already shows.
6. The contract (`design/architecture/contracts/agent-deployer.openapi.yaml`) is shared by every deployer and its
   callers: it changes only through a decision.
7. A decision that changes the architecture gets an ADR in `design/architecture/decisions/`.

By contributing, you agree that your contribution is licensed under Apache-2.0.
