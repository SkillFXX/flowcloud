// Traductions. Chaque langue est un fichier plat `src/locales/<code>.json` (clé → texte) ; le français
// (`fr.json`) est la référence. Une clé absente d'une langue s'affiche en français : une traduction
// incomplète ne casse rien. Pour ajouter une langue, voir CONTRIBUTING.md.
const files = import.meta.glob('../locales/*.json', { eager: true, import: 'default' });
const catalogs = Object.fromEntries(Object.entries(files).map(([path, messages]) => [path.match(/([^/]+)\.json$/)[1], messages]));
const reference = catalogs.fr ?? {};

// Les langues proposées : chaque fichier donne son propre nom dans `_name`.
export const languages = Object.entries(catalogs)
	.map(([code, m]) => ({ code, name: m._name || code }))
	.sort((a, b) => (a.code === 'fr' ? -1 : b.code === 'fr' ? 1 : a.name.localeCompare(b.name)));

// Langue du navigateur la plus proche d'une langue disponible (« en-GB » → « en »).
function detect() {
	for (const wanted of navigator.languages ?? []) {
		const code = wanted.toLowerCase();
		const found = Object.keys(catalogs).find((c) => c.toLowerCase() === code) ?? Object.keys(catalogs).find((c) => c.toLowerCase() === code.split('-')[0]);
		if (found) return found;
	}
	return 'fr';
}
const known = (code) => (code in catalogs ? code : null);

export const i18n = $state({ locale: known(localStorage.getItem('lang')) ?? detect() });

// Appelé à la connexion avec la langue du compte, ou quand la personne en choisit une autre.
export function setLocale(code) {
	const locale = known(code) ?? i18n.locale;
	i18n.locale = locale;
	localStorage.setItem('lang', locale);
	document.documentElement.lang = locale;
}
document.documentElement.lang = i18n.locale;

// t('cle') ou t('cle', { nom: 'x' }) pour « {nom} » ; avec { count }, on cherche cle.one, cle.other…
// selon la règle de pluriel de la langue.
export function t(key, params) {
	const messages = catalogs[i18n.locale] ?? reference;
	let text;
	if (params && typeof params.count === 'number') {
		const rule = new Intl.PluralRules(i18n.locale).select(params.count);
		text = messages[`${key}.${rule}`] ?? messages[`${key}.other`] ?? reference[`${key}.${rule}`] ?? reference[`${key}.other`];
	}
	text ??= messages[key] ?? reference[key] ?? key;
	return params ? text.replace(/\{(\w+)\}/g, (all, name) => (name in params ? String(params[name]) : all)) : text;
}


// Les espaces personnels sont créés par le serveur avec un nom français : on les affiche traduits.
const builtin = { 'Mes fichiers': 'space.my_files', 'Mes photos': 'space.my_photos' };
export function spaceName(name) {
	if (builtin[name]) return t(builtin[name]);
	// Résultats de recherche dans un partage reçu : « Partagé par <nom> ».
	const from = name.match(/^Partagé par (.+)$/);
	return from ? t('public.shared_by', { name: from[1] }) : name;
}
