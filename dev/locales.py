#!/usr/bin/env python3
"""Checks the interface language files (web/src/locales/*.json).

A missing translation is not an error: French is shown instead. The script only reports
real mistakes: invalid JSON, keys unknown to French, different {name} variables,
and keys used in the code but missing from fr.json.

    python3 dev/locales.py            summary per language
    python3 dev/locales.py -v         also lists the keys to translate
    python3 dev/locales.py en -v      a single language
"""
import json, re, sys
from pathlib import Path

WEB = Path(__file__).resolve().parent.parent / 'web' / 'src'
args = [a for a in sys.argv[1:] if not a.startswith('-')]
verbose = '-v' in sys.argv

def load(path):
    try:
        data = json.loads(path.read_text(encoding='utf-8'))
    except ValueError as e:
        sys.exit(f'{path.name}: invalid JSON ({e})')
    if not isinstance(data, dict) or not all(isinstance(v, str) for v in data.values()):
        sys.exit(f'{path.name}: must be an object of key → text')
    return data

fr = load(WEB / 'locales' / 'fr.json')
variables = lambda text: sorted(set(re.findall(r'\{(\w+)\}', text)))
errors = 0

# Keys used in the code: t('key'); plurals are written key.one / key.other.
used = set()
for f in [*WEB.glob('lib/**/*.*'), *WEB.glob('routes/**/*.*')]:
    if f.suffix in ('.svelte', '.js') and f.name != 'i18n.svelte.js':
        used |= set(re.findall(r"\bt\('([\w.]+)'", f.read_text(encoding='utf-8')))
known = lambda key: key in fr or f'{key}.other' in fr
for key in sorted(k for k in used if not known(k)):
    print(f'fr.json: key used in the code but missing: {key}')
    errors += 1

for path in sorted((WEB / 'locales').glob('*.json')):
    code = path.stem
    if code == 'fr' or (args and code not in args):
        continue
    data = load(path)
    missing = [k for k in fr if k not in data and not k.startswith('_')]
    for key in data:
        if key not in fr:
            print(f'{code}: unknown key (not in fr.json): {key}')
            errors += 1
        elif variables(data[key]) != variables(fr[key]) and not key.startswith('_'):
            print(f'{code}: {key}: variables {variables(data[key])} instead of {variables(fr[key])}')
            errors += 1
    if '_name' not in data:
        print(f'{code}: "_name" is missing (the name of the language, in that language)')
        errors += 1
    done = len(fr) - len(missing) - 1
    print(f'{code} ({data.get("_name", "?")}): {done}/{len(fr) - 1} translated, {len(missing)} missing (shown in French)')
    if verbose:
        for key in missing:
            print(f'    {key} = {fr[key]}')
sys.exit(1 if errors else 0)
