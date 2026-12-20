---
paths:
  - "packages/agent-deployer/**"
---

# Archétype go-service : agent deployer en Go

Go pour les agent deployers : un code commun à tous les runtimes, la bibliothèque de référence de chaque runtime
étant en Go.

```
cmd/<package>/main.go     racine de composition : lit la configuration, assemble les dossiers de internal/
internal/<dossier>/       une responsabilité (contrat, cœur, runtime, client d'un système), avec ses tests
internal/integration/     tests d'intégration (build tag integration) contre la pile en marche
go.mod, go.sum            versions de Go et des dépendances épinglées, tous deux commités
```

## Règles

- Le cœur (`internal/deployer`) ne dépend d'aucun runtime ni système que par ses interfaces ; un nouveau runtime est
  un nouveau dossier, le cœur ne change pas.
- Le contrat (`design/architecture/contracts/agent-deployer.openapi.yaml`) est le même pour tout deployer : il change
  seulement par une décision, la factory et les pipelines de l'entreprise l'appellent.
- Ce que lisent les autres systèmes ne change que par une décision : variables d'environnement, chemins du vault,
  annotations du registre, labels des conteneurs.
- Une dépendance tirée d'un fork passe par un `replace` épinglé sur un commit, retiré dès que le changement est
  publié en amont.
- `gofmt`, `go vet` (avec et sans `-tags=integration`) et `go test ./...` passent sans erreur.
- Une règle qui ne tient qu'avec la pile en marche (jeton Keycloak, runtime, registre, vault ensemble) se teste dans
  `internal/integration` ; le reste en test unitaire, à côté du code.
- Un test d'intégration crée ses propres agents sous un nom unique, les retire et n'en suppose aucun autre : la pile
  peut avoir servi à un autre passage.
- Une erreur se renvoie avec son contexte (`fmt.Errorf("…: %w", err)`), jamais ignorée ; pas de `panic` hors de
  `main`.
- Taille des fichiers : 300 lignes, 500 pour un fichier de test.
