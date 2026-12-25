<script>
	import { t, spaceName } from './i18n.svelte.js';
	// Des éléments montrés hors de leur dossier : favoris, récents, gros fichiers, doublons.
	import { FolderOpen, Star, Trash2 } from '@lucide/svelte';
	import FileIcon from './FileIcon.svelte';
	import { api, formatDate, formatSize, openFile, setStar } from './api.js';

	let { items, navigate, onchange, trashable = false } = $props();
	let error = $state('');

	const parent = (p) => p.split('/').slice(0, -1).join('/');
	const goTo = (it, path) => navigate({ view: it.space.startsWith('p') ? 'shared' : 'files', space: it.space, path });
	const open = (it) => (it.dir ? goTo(it, it.path) : openFile(it.space, it.path, it.name));

	async function run(action) {
		try {
			await action();
			error = '';
		} catch (e) {
			error = e.message;
		}
		onchange?.();
	}
	const trash = (it) => run(() => api('DELETE', `/spaces/${it.space}/files?path=${encodeURIComponent(it.path)}`));
</script>

{#if error}<p class="error" role="alert">{error}</p>{/if}
<ul class="rows">
	{#each items as it (it.space + '/' + it.path)}
		<li>
			<FileIcon name={it.name} dir={it.dir} />
			<span class="what">
				<button class="link name" onclick={() => open(it)}>{it.name}</button>
				<span class="muted">{spaceName(it.where)}{parent(it.path) ? ' / ' + parent(it.path) : ''}</span>
			</span>
			<span class="muted">{it.dir ? '' : formatSize(it.size) + ' · '}{formatDate(it.modified)}</span>
			<button class={{ icon: true, on: it.starred }} title={it.starred ? t('marks.unstar') : t('marks.star')} aria-label={it.starred ? t('marks.unstar') : t('marks.star')} onclick={() => run(() => setStar(it.space, it.path, !it.starred))}><Star size={18} fill={it.starred ? 'currentColor' : 'none'} /></button>
			<!-- Un fichier partagé seul n'a pas de dossier à ouvrir. -->
			{#if it.path}<button class="icon" title={t('search.open_folder')} aria-label={t('search.open_folder')} onclick={() => goTo(it, parent(it.path))}><FolderOpen size={18} /></button>{/if}
			{#if trashable && it.canWrite}<button class="icon" title={t('files.trash')} aria-label={t('files.trash')} onclick={() => trash(it)}><Trash2 size={18} /></button>{/if}
		</li>
	{/each}
</ul>

<style>
	.what {
		flex: 1;
		min-width: 9rem;
		display: flex;
		flex-direction: column;
		align-items: flex-start;
		overflow-wrap: anywhere;
	}
	.name {
		padding-left: 0;
		text-align: left;
		font-weight: 500;
	}
	.muted {
		font-size: 0.85rem;
	}
	.on {
		color: var(--accent);
	}
</style>
