#!/usr/bin/env python3
"""Vérifie les fichiers de langue de l'interface (web/src/locales/*.json).

Une traduction manquante n'est pas une erreur : le français s'affiche à sa place. Le script signale
seulement ce qui est faux : JSON invalide, clé inconnue du français, variables {nom} différentes,
et clés utilisées dans le code mais absentes de fr.json.

    python3 dev/locales.py            résumé par langue
    python3 dev/locales.py -v         liste aussi les clés à traduire
    python3 dev/locales.py en -v      une seule langue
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
        sys.exit(f'{path.name} : JSON invalide ({e})')
    if not isinstance(data, dict) or not all(isinstance(v, str) for v in data.values()):
        sys.exit(f'{path.name} : doit être un objet clé → texte')
    return data

fr = load(WEB / 'locales' / 'fr.json')
variables = lambda text: sorted(set(re.findall(r'\{(\w+)\}', text)))
errors = 0

# Clés utilisées dans le code : t('cle') ; les pluriels s'écrivent cle.one / cle.other.
used = set()
for f in [*WEB.glob('lib/**/*.*'), *WEB.glob('routes/**/*.*')]:
    if f.suffix in ('.svelte', '.js') and f.name != 'i18n.svelte.js':
        used |= set(re.findall(r"\bt\('([\w.]+)'", f.read_text(encoding='utf-8')))
known = lambda key: key in fr or f'{key}.other' in fr
for key in sorted(k for k in used if not known(k)):
    print(f'fr.json : clé utilisée dans le code mais absente : {key}')
    errors += 1

for path in sorted((WEB / 'locales').glob('*.json')):
    code = path.stem
    if code == 'fr' or (args and code not in args):
        continue
    data = load(path)
    missing = [k for k in fr if k not in data and not k.startswith('_')]
    for key in data:
        if key not in fr:
            print(f'{code} : clé inconnue (absente de fr.json) : {key}')
            errors += 1
        elif variables(data[key]) != variables(fr[key]) and not key.startswith('_'):
            print(f'{code} : {key} : variables {variables(data[key])} au lieu de {variables(fr[key])}')
            errors += 1
    if '_name' not in data:
        print(f'{code} : « _name » manque (le nom de la langue, dans la langue)')
        errors += 1
    done = len(fr) - len(missing) - 1
    print(f'{code} ({data.get("_name", "?")}) : {done}/{len(fr) - 1} traduit, {len(missing)} manquant(s) affiché(s) en français')
    if verbose:
        for key in missing:
            print(f'    {key} = {fr[key]}')
sys.exit(1 if errors else 0)
