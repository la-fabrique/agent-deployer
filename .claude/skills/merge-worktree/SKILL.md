---
name: merge-worktree
description: Fusionne dans main la branche d'un worktree de .claude/worktrees/ (commit de merge), puis supprime le worktree et sa branche, via npm run worktree:merge. À utiliser quand l'utilisateur demande de merger, intégrer, fusionner ou nettoyer un worktree, ou de ramener le travail d'un worktree sur main.
argument-hint: "[worktree, ex. « fix-offline-logout-test » ; par défaut celui de la session]"
---

# Fusionner et nettoyer un worktree

Entrée : `$ARGUMENTS`, le nom du worktree sous `.claude/worktrees/`. S'il est vide : le worktree de la session
courante, sinon demander lequel parmi ceux de `git worktree list`.

## Principe

La fusion se fait toujours **depuis la copie principale, sur `main`**, par le script `scripts/worktree-merge.sh` du skill. Le script
vérifie tout avant d'agir et ne supprime rien si une étape échoue.

```
 worktree (branche worktree-<nom>)          copie principale (main)
 ┌──────────────────────────┐               ┌──────────────────────────────┐
 │ 1. tout commité          │               │ 3. npm run worktree:merge    │
 │ 2. checks verts          │──ExitWorktree▶│    ├─ git merge --no-ff      │
 └──────────────────────────┘    (keep)     │    ├─ git worktree remove    │
                                            │    └─ git branch -d          │
                                            └──────────────────────────────┘
```

## Étapes

1. **Finir le travail dans le worktree** (si la session y est encore) :
   - `git status` : tout doit être commité ; sinon commiter avec le skill `git-commit` (rien n'est jeté) ;
   - `npm run check` doit passer.
2. **Sortir du worktree** : `ExitWorktree` avec `action: "keep"`. Jamais `remove` : il supprimerait le worktree
   sans le fusionner. Le verrou de la session est levé à la sortie ; tant qu'une session y travaille, le script
   refuse.
3. **Lancer la fusion** depuis la copie principale : `npm run worktree:merge -- <nom>`.
4. **Rendre compte** : commits intégrés, hash du commit de merge (`git log -1 --oneline`), worktree et branche
   supprimés.

## Refus du script et suite à donner

| Message | Suite |
|---|---|
| `à lancer depuis la copie principale` | `ExitWorktree` (`keep`), puis relancer |
| `la copie principale n'est pas sur main` | demander à l'utilisateur : ne pas changer de branche à sa place |
| `modifications non commitées` | revenir à l'étape 1 |
| `verrouillé par une session encore active` | autre session Claude dans ce worktree : demander à l'utilisateur de la fermer |
| `conteneurs lancés depuis le worktree` | proposer `docker compose down`, puis relancer la pile depuis la copie principale si besoin |
| `fusion impossible` | merge annulé, worktree conservé : montrer les fichiers en conflit avec les modifications locales de `main` et demander comment trancher |

## Règles

- Ne jamais forcer : pas de `--force` sur `git worktree remove` ni de `git branch -D`, pas de `git stash` des
  modifications de `main`, pas de push.
- Les modifications non commitées de la copie principale appartiennent à l'utilisateur : ne pas y toucher. Git
  refuse lui-même la fusion si elles portent sur les mêmes fichiers.
