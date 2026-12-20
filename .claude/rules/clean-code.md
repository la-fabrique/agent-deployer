---
paths:
  - "packages/**"
  - "scripts/**"
---

# Clean code

Ce que gofmt, go vet et les limites de taille d'`architecture.md` ne vérifient pas.

- **Nommage** : le vocabulaire du modèle C4 et du glossaire (`design/architecture/README.md`), un seul nom par
  concept dans un package. Un nom qui a besoin d'un commentaire se renomme ; un commentaire, en anglais et
  autoportant, dit le *pourquoi* (contrainte, choix non évident), jamais le *quoi* ni le *comment*, et ne cite aucun
  ADR.
- **Fonctions** : une seule chose, à un seul niveau d'abstraction. Une fonction de haut niveau se lit comme une suite
  d'étapes nommées. Au plus 4 paramètres, pas de booléen qui aiguille le comportement. Pas d'effet de bord caché :
  `get…`, `find…`, `is…` ne modifient rien.
- **DRY** : une règle métier, un format ou une constante a une seule source dans le package. Entre packages,
  l'import est interdit : un doublon entre deux packages se laisse en l'état ou devient une décision d'architecture.
- **Tests** : le nom décrit le comportement attendu (`TestOnlyAPublisherChangesTheAgents`).
- **Boy-scout** : nettoyer les lignes qu'on modifie (renommer, extraire, supprimer le code mort) ; toute
  réorganisation plus large est une tâche à part.
