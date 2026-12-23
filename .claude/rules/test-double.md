---
paths:
  - "packages/dev-agent/**"
  - "packages/dev-registry-llm-key/**"
  - "packages/dev-llm/**"
---

# Archétype test-double : système extérieur simulé

Un double simule pour les tests et le développement ce qui entoure le deployer : un agent publié (`dev-agent`), le
registre de clés LLM (`dev-registry-llm-key`, contrat dans `design/architecture/contracts/`), le LLM (`dev-llm`, API
Anthropic Messages).

## Règles

- Il ne parle que le standard ou le contrat qu'il simule, et ne recopie aucune logique du deployer.
- Un comportement de test se choisit par des données (scénarios nommés, fichiers présents ou absents), pas par du
  code propre à un test.
- Aucun package de production n'en dépend ; il ne se lance que dans la pile de développement et de test.
- En Go, avec l'organisation du `go-service` (`cmd/<package>/main.go`, `internal/<dossier>/`) : `npm run check`
  le vérifie de la même façon.
