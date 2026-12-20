# Contribuer

## Traduire FlowCloud

L'interface est traduite par de simples fichiers JSON, un par langue, dans
[`web/src/locales/`](web/src/locales). Aucune compétence en programmation n'est nécessaire.

- `fr.json` est la référence : il contient tous les textes.
- Chaque autre fichier (`en.json`…) associe les mêmes clés à leur traduction.
- **Une traduction peut être incomplète** : un texte absent s'affiche en français, sans erreur.
  On peut donc proposer une langue à moitié traduite, et la compléter plus tard.

### Ajouter une langue

1. Copiez `web/src/locales/en.json` en `web/src/locales/<code>.json`, avec le code de la langue
   (`de`, `es`, `pt-BR`…).
2. Changez `_name` : le nom de la langue, écrit dans cette langue (« Deutsch », « Español »).
3. Traduisez les valeurs, jamais les clés. Vous pouvez supprimer les lignes que vous ne traduisez pas.
4. Ouvrez une demande de fusion (pull request). La langue apparaît toute seule dans
   *Paramètres → Préférences → Langue*.

### Corriger une traduction

Modifiez la valeur dans le fichier de la langue, rien d'autre.

### Règles

- Gardez les variables entre accolades telles quelles : `"Extraction de {name}"` devient
  `"Extracting {name}"`. On peut les déplacer dans la phrase.
- Les pluriels ont une clé par forme : `cle.one`, `cle.other`, et selon la langue `cle.zero`, `cle.two`,
  `cle.few`, `cle.many` (les catégories de [`Intl.PluralRules`](https://developer.mozilla.org/docs/Web/JavaScript/Reference/Global_Objects/Intl/PluralRules)).
  La variable `{count}` reçoit le nombre.
- `format.units` donne les unités de taille séparées par des virgules : octet, kilo, méga, giga, téra.
- Les messages d'erreur renvoyés par le serveur ne sont pas encore traduits.

### Vérifier

```bash
python3 dev/locales.py        # résumé par langue : traduit, manquant
python3 dev/locales.py de -v  # liste ce qu'il reste à traduire en allemand
```

Le script ne signale comme erreurs que le JSON invalide, les clés inconnues et les variables
différentes du français. Les traductions manquantes n'en sont pas.

## Ajouter un texte à l'interface (développeurs)

Dans le code, jamais de phrase en dur : `{t('files.new_folder')}` (`import { t } from './i18n.svelte.js'`).
Ajoutez la clé et son texte français dans `fr.json` ; les autres langues retombent sur le français
jusqu'à ce que quelqu'un les traduise. Une variable : `t('files.extracting', { name })`. Un pluriel :
`t('trash.confirm_empty', { count })` avec les clés `.one` et `.other`.
Un texte fixé à l'ouverture d'un écran (une constante de script) reste à jour : changer de langue
reconstruit l'interface.
