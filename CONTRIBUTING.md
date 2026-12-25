# Contributing

Documentation, scripts, issues and pull requests are in English. Older code comments are in French.

## Translating FlowCloud

The interface is translated with simple JSON files, one per language, in
[`web/src/locales/`](web/src/locales). No programming skills are needed.

- `fr.json` is the reference: it contains every text.
- Every other file (`en.json`...) maps the same keys to their translation. `en.json` is complete: you can translate from it.
- **A translation can be incomplete**: a missing text is shown in French, without any error.
  You can submit a half-translated language and complete it later.

### Adding a language

1. Copy `web/src/locales/en.json` to `web/src/locales/<code>.json`, using the language code
   (`de`, `es`, `pt-BR`...).
2. Change `_name`: the name of the language, written in that language ("Deutsch", "Español").
3. Translate the values, never the keys. You can delete the lines you do not translate.
4. Open a pull request. The language shows up by itself in *Settings → Preferences → Language*.

### Fixing a translation

Change the value in the language file, nothing else.

### Rules

- Keep the variables in braces as they are: `"Extracting {name}"` becomes `"Extraction de {name}"` in French.
  You can move them within the sentence.
- Plurals have one key per form: `key.one`, `key.other`, and depending on the language `key.zero`, `key.two`,
  `key.few`, `key.many` (the [`Intl.PluralRules`](https://developer.mozilla.org/docs/Web/JavaScript/Reference/Global_Objects/Intl/PluralRules) categories).
  The `{count}` variable holds the number.
- `format.units` lists the size units separated by commas: byte, kilo, mega, giga, tera.
- Error messages sent by the server are not translated yet.

### Checking

```bash
python3 dev/locales.py        # summary per language: translated, missing
python3 dev/locales.py de -v  # lists what is left to translate in German
```

The script only reports invalid JSON, unknown keys and variables that differ from the French as errors.
Missing translations are not errors.

## Adding a text to the interface (developers)

Never hard-code a sentence: use `{t('files.new_folder')}` (`import { t } from './i18n.svelte.js'`).
Add the key with its French text to `fr.json` and its English text to `en.json`; other languages fall back to French
until someone translates them. A variable: `t('files.extracting', { name })`. A plural:
`t('trash.confirm_empty', { count })` with the `.one` and `.other` keys.
A text set when a screen opens (a script constant) stays up to date: changing the language rebuilds
the interface.
