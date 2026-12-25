import { api } from './api.js';

// La vue affichée déclare ici ce que propose le bouton « Nouveau » de la barre du haut.
// selection : { count, clear, actions: [{ label, icon, run | href, danger }] } remplace la recherche.
export const shell = $state({ actions: [], selection: null });

// Dossiers épinglés, affichés sous « Mes fichiers » et modifiables depuis l'explorateur.
export const pins = $state({ list: [] });
export const loadPins = async () => (pins.list = await api('GET', '/pins'));
export const findPin = (space, path) => pins.list.find((p) => p.space === String(space) && p.path === path);
export async function togglePin(space, path) {
	const pin = findPin(space, path);
	if (pin) await api('DELETE', `/pins/${pin.id}`);
	else await api('POST', '/pins', { space: String(space), path });
	await loadPins();
}

// Liste ou grille : le même choix dans toutes les vues.
export const listing = $state({ view: localStorage.getItem('view') === 'list' ? 'list' : 'grid' });
export const toggleView = () => localStorage.setItem('view', (listing.view = listing.view === 'grid' ? 'list' : 'grid'));

// Presse-papiers des fichiers : copier ou couper ici, coller dans n'importe quel dossier.
export const clipboard = $state({ space: '', dir: '', names: [], cut: false });
