---
paths:
  - "design/architecture/**"
---

# Modèle C4 et ADR : fichiers, descriptions, références et liens

## Fichiers

| Chemin (`design/architecture/`) | Contenu |
|---|---|
| `workspace.json` | modèle C4 au format du plugin `c4-architecture` (skill `c4-design`) |
| `workspace.html` | diagrammes rendus depuis `workspace.json`, jamais édités à la main |
| `decisions/00nn-title.md` | un ADR par fichier, écrit et remplacé avec le skill `c4-adr` |
| `README.md` | synthèse, hypothèses, hors périmètre, risques acceptés, points ouverts, glossaire : un seul fichier |

- Le modèle s'écrit et se rend avec le skill `c4-design` : après chaque modification, `validate --json`, `inspect`, puis `render` vers `workspace.html`. Les deux fichiers se commitent ensemble.
- Pas de `$schema` dans `workspace.json` (le chemin du plugin change à chaque mise à jour).
- Une décision prise en modélisant (choix d'un container, d'une technologie, d'une relation) donne un ADR dans la même tâche, écrit avec le skill `c4-adr` ; ses risques et questions vont dans `README.md` (Rn, Pn…).

## Descriptions du modèle

Une description de diagramme dit **ce que fait** l'élément, pas comment ni pourquoi : le détail et la justification vont dans l'ADR.

| Élément | Longueur maximale |
|---|---|
| personne, système, container, component | une phrase, 120 caractères |
| description d'une vue | une phrase, 120 caractères |
| relation | un groupe verbal, 60 caractères |
| technologie | 40 caractères |

- Pas d'énumération de fonctionnalités, pas de point-virgule ni de parenthèse explicative.
- Aucune référence (ADR n, Hn, Xn, Rn, Pn) et aucun lien, ni dans les descriptions, ni dans les titres de vues.

```
// Trop long
{ "id": "factory", "name": "Factory", "technology": "Web application (SPA)",
  "description": "Interface where a person chats with the assistant: questions, MCP choice, YAML preview, […] (ADR 3)." }
// Attendu
{ "id": "factory", "name": "Factory", "technology": "Web application (SPA)",
  "description": "Interface where a person creates an agent with the assistant." }
```

## Identifiants (`README.md`, `decisions/`)

Ne cite que des identifiants qui existent tels quels :

- « ADR n » : fichier de `decisions/` titré `# 000n.` ;
- Hn, Xn, Rn, Pn : entrée définie dans `README.md`.

Aucune notation venant d'ailleurs (notes de conversation, docs d'un projet claude.ai), par exemple « D21 ». Dans le doute, aucune référence.

## Liens

Dans `README.md` et `decisions/`, chaque référence est un lien Markdown relatif.

| Cible | Depuis `decisions/` | Depuis `README.md` |
|---|---|---|
| ADR | `[ADR n](00nn-title.md)` | `[ADR n](decisions/00nn-title.md)` |
| Vue | `[View](../workspace.html#<key>)` | `[View](workspace.html#<key>)` |
| Hn, Xn, Rn, Pn | `../README.md#<anchor>` | `#<anchor>` |

Ancres : `#hypotheses-to-confirm` (H), `#out-of-scope` (X), `#accepted-risks` (R), `#open-points` (P). Pas de lien sur la définition elle-même (`**H1.**`).

## Lien avec le code

Le modèle décrit le code. Aucune vérification automatique : le rattachement se fait à la main, dans la même tâche que le code.

| Élément | Propriété (`properties`) | Valeur |
|---|---|---|
| container construit depuis un package | `code` | chemin depuis la racine : `packages/agent-deployer` |
| component d'un container | `code` | chemins relatifs au package, séparés par des virgules : `internal/deployer, internal/docker` |
| système externe remplacé en développement par un package | `code` | chemin depuis la racine : `packages/iam-keycloak` |

```json
{
  "id": "dockerDeployer", "name": "Docker deployer", "description": "…", "technology": "Go",
  "properties": [{ "name": "code", "value": "packages/agent-deployer" }]
}
```

- Nouveau package : le rattacher au modèle dans la même tâche (propriété `code` du container ou du système qu'il remplace en développement).
- Écart constaté : corriger le côté qui a tort. Le code contredit une décision : corriger le code. Le modèle est en retard sur le code : mettre à jour `workspace.json` (et remplacer l'ADR concerné, skill `c4-adr`).
