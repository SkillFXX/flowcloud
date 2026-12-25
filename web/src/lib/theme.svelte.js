// Thème : clair, sombre, ou celui de l'appareil (« auto »).
import { api } from './api.js';

const system = matchMedia('(prefers-color-scheme: light)');
export const theme = $state({ choice: localStorage.getItem('theme') || 'auto', shown: document.documentElement.dataset.theme });

export function applyTheme(choice) {
	theme.choice = choice;
	theme.shown = choice === 'auto' ? (system.matches ? 'light' : 'dark') : choice;
	document.documentElement.dataset.theme = theme.shown;
	document.querySelector('meta[name=theme-color]').content = getComputedStyle(document.documentElement).getPropertyValue('--bg').trim();
	localStorage.setItem('theme', choice); // lu par app.html avant l'affichage
}
system.addEventListener('change', () => applyTheme(theme.choice));

// Le choix est gardé sur le compte : il suit la personne d'un appareil à l'autre.
export async function chooseTheme(choice, language = 'fr') {
	applyTheme(choice);
	await api('PUT', '/account/preferences', { theme: choice, language });
}
