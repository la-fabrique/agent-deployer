---
name: compact-adrs
description: Compacte les ADR de design/architecture/decisions/ - chaque ADR remplacé (superseded) est fusionné dans celui qui le remplace, puis les ADR sont renumérotés de 1 à N et les références répercutées (docs), via npm run adr:compact. Ensuite, rien ne montre qu'une décision a été remplacée. À utiliser quand l'utilisateur demande de compacter, nettoyer, fusionner ou renuméroter les ADR.
disable-model-invocation: true
---

# Compacter les ADR

Exception voulue à la règle « un nouvel ADR remplace l'ancien » : on réécrit l'historique des décisions. Seul
git en garde la trace.

## Principe

Une chaîne (A remplacé par B, lui-même remplacé par C) devient un seul ADR. Il reprend le texte du dernier ADR
de la chaîne et prend la place du plus ancien. Ensuite, tous les ADR sont renumérotés de 1 à N.

```
 avant                                         après
 0007 Docker Agent v1.165.0 (superseded) ─┐
 0013 Docker Agent 1.167.0+  ─────────────┴──▶ 0007 Docker Agent 1.167.0+
 0012 Publication by the assistant ──────────▶ 0011 Publication by the assistant
```

Le script `scripts/adr-compact.mjs` du skill fait tout ce qui est mécanique : il déduit les chaînes du
`superseded-by`, supprime les ADR remplacés, renomme les fichiers, remet `supersedes`/`superseded-by` à
`null` et réécrit les références. Le texte, c'est toi qui le réécris.

## Étapes

1. **Arbre propre** : `git status` doit être vide. Sinon, s'arrêter et demander de commiter avant.
2. **Plan** : `npm run adr:compact` affiche les chaînes et les nouveaux numéros, sans rien modifier. S'il
   n'y a rien à compacter, s'arrêter là.
3. **Analyser chaque chaîne** avant d'écrire. Lire tous ses ADR, puis tout ce qui les cite (autres ADR,
   `README.md` de l'architecture, docs) et les éléments de `workspace.json` de leurs `elements` :
   - ce que l'ancienne décision fixait et que le survivant ne tranche plus (contrainte, conséquence, risque) :
     encore vrai, à reprendre, ou caduc ;
   - un ADR, une hypothèse, un risque ou un point ouvert du `README.md` de l'architecture, construit sur
     l'ancienne décision et que le survivant contredit ;
   - le modèle C4 : montre-t-il ce que dit la décision fusionnée (relations, technologies) ? Sinon le noter,
     sans le modifier ;
   - deux décisions survivantes qui, une fois les numéros rapprochés, se recouvrent ou se contredisent.

   Présenter l'analyse par chaîne : ce qui est repris, ce qui est abandonné, les contradictions trouvées. Une
   contradiction se tranche avec l'utilisateur, une à la fois. Elle ne se corrige pas en silence, et elle se
   règle avant le compactage (nouvel ADR ou correction du texte en cause). Continuer seulement après son
   accord.
4. **Réécrire chaque ADR survivant** d'une chaîne, comme s'il était la décision d'origine :
   - reprendre des ADR remplacés ce qui tient encore (contexte, conséquence) et que le survivant ne dit pas ;
   - supprimer tout récit du changement : lien ou mention des ADR remplacés, « replaces », « now »,
     « no longer », l'ancienne option présentée comme celle d'avant, les écarts entre versions ;
   - l'ancienne solution peut rester dans « Options considered », comme option écartée ;
   - garder `date` et `elements` du survivant, en ajoutant les `elements` encore justes des ADR remplacés ;
   - ne pas toucher aux ADR remplacés ni aux numéros : c'est le script qui s'en charge.
5. **Appliquer** : `npm run adr:compact -- --apply`. Le script refuse tant qu'un survivant cite un ADR de sa
   chaîne : corriger le texte et relancer.
6. **Références à vérifier** : le script liste les `ADR n` sans lien hors de `decisions/` et du `README.md` de l'architecture, et ne les
   change pas : elles peuvent viser un autre corpus d'ADR (numéro inconnu). Pour chacune, montrer la ligne à
   l'utilisateur et lui demander que faire : renuméroter, supprimer (le code ne doit citer aucun ADR) ou
   laisser.
7. **Relire le sens** : chaque lien qui visait un ADR remplacé pointe maintenant vers le survivant. Vérifier dans
   le diff que le texte qui le cite reste vrai avec la décision fusionnée.
8. **Régénérer** : le rendu `workspace.html` (skill `c4-design`), les écarts `workspace.drift.*` (skill
   `c4-drift`).
9. **Contrôler**, puis rendre compte (chaînes fusionnées, numéros changés, références laissées) :
   - `grep -rniE "supersed|replac" design/architecture/decisions` : seulement `supersedes: null` et
     `superseded-by: null` ;
   - aucune occurrence des anciens noms de fichiers dans le dépôt (hors `.git`) ;
   - `npm run adr:compact` répond « Rien à compacter » ;
   - `npm run check` passe.

Ne pas commiter : l'utilisateur relit le diff d'abord.
