// Éléments montrés hors de leur dossier (recherche, récents, favoris, stockage) : ce qu'ils affichent et ce qu'on peut en faire.
import { Download, ExternalLink, FolderOpen, Pin, PinOff, Star, StarOff, Trash2 } from '@lucide/svelte';
import { t, spaceName } from './i18n.svelte.js';
import { api, contentUrl, openFile, setStar, thumbOf } from './api.js';
import { findPin, togglePin } from './shell.svelte.js';

const parent = (path) => path.split('/').slice(0, -1).join('/');
const goTo = (it, path, navigate) => navigate({ view: it.space.startsWith('p') ? 'shared' : 'files', space: it.space, path });

// Un même fichier peut être vu par deux accès : la clé porte les deux.
export const toItem = (it) => ({
	...it,
	key: `${it.space}/${it.path}`,
	sub: [spaceName(it.where), ...parent(it.path).split('/').filter(Boolean)].join(' / '),
	thumb: thumbOf(it.space, it.path, it)
});

export const openItem = (it, navigate) => (it.dir ? goTo(it, it.path, navigate) : openFile(it.space, it.path, it.name));

// run exécute une action puis recharge la page.
export function itemActions(it, { navigate, run, open = () => openItem(it, navigate), quick = 'folder' }) {
	const pinned = !!findPin(it.space, it.path);
	return [
		{ label: t('common.open'), icon: ExternalLink, run: open },
		// Un fichier partagé seul n'a pas de dossier à ouvrir.
		it.path && { label: t('search.open_folder'), icon: FolderOpen, quick: quick === 'folder', run: () => goTo(it, parent(it.path), navigate) },
		{ separator: true },
		{ label: it.dir ? t('files.download_zip') : t('common.download'), icon: Download, href: contentUrl(it.space, it.path, true) },
		it.path && { label: it.starred ? t('marks.unstar') : t('marks.star'), icon: it.starred ? StarOff : Star, run: () => run(() => setStar(it.space, it.path, !it.starred)) },
		it.dir && { label: pinned ? t('files.unpin') : t('files.pin'), icon: pinned ? PinOff : Pin, run: () => run(() => togglePin(it.space, it.path)) },
		it.canWrite && it.path && { separator: true },
		it.canWrite && it.path && {
			label: t('files.trash'), icon: Trash2, danger: true, quick: quick === 'trash',
			run: () => run(() => api('DELETE', `/spaces/${it.space}/files?path=${encodeURIComponent(it.path)}`))
		}
	].filter(Boolean);
}
