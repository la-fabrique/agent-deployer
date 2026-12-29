---
paths:
  - "packages/**"
  - "scripts/**"
---

# Architecture du code : règles communes

Chaque dossier de `packages/` est déployé seul.

| Package | Archétype | Règles |
|---|---|---|
| `agent-deployer` | `go-service` : le deployer Docker, cœur commun à tous les runtimes | `go-service.md` |
| `produced-agent` | image de tout agent publié (Docker Agent à une version épinglée), sans code Go | aucune |
| `dev-agent`, `dev-registry-llm-key`, `dev-llm` | `test-double` : agent publié, registre de clés LLM et LLM simulés | `test-double.md` |
| `iam-keycloak`, `vault-openbao` | configuration de développement (realm Keycloak, vault OpenBao) | aucune |

## Vérifier

- `npm run check` : tous les packages Go ; `npm run check -- <package>` : un seul. Format, vet, tests unitaires,
  organisation des fichiers et taille (`scripts/check.sh`).
- `npm run stack:verify [-- -run <regexp>]` : tests d'intégration contre la pile de développement, quand le
  comportement du deployer a changé.
- Les hooks Claude Code formatent et analysent chaque fichier Go modifié, puis lancent `npm run check` avant la fin
  d'une tâche. Une tâche n'est pas terminée tant que `npm run check` échoue.
- `npm run fix` applique le formatage (gofmt).

## Règles communes à tous les packages

- **Aucune dépendance circulaire**, aucun import d'un autre package : un package est déployé seul.
- **Taille des fichiers** : 300 lignes, 500 pour un fichier de test. Au-delà : découper par responsabilité.
- **Clean code** : nommage expressif, fonctions courtes à responsabilité unique, lisibilité, règle du boy-scout ;
  détail dans `clean-code.md`.

Quand une règle bloque, corriger le code ; si la règle paraît fausse, s'arrêter et le signaler.

## Nouveau package

1. Le créer sous `packages/<package>/`, avec son propre `go.mod` (Go seulement) et l'ajouter au tableau ci-dessus.
2. Ajouter `packages/<package>/**` aux `paths` de `.claude/rules/<archétype>.md`.
3. Le rattacher au modèle C4 : propriété `code` du container (`.claude/rules/c4-docs.md`, « Lien avec le code »).
4. `npm run check -- <package>` doit passer avant tout commit.
