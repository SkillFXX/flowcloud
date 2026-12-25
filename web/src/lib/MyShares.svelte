<script>
	import { t, spaceName } from './i18n.svelte.js';
	// Ce que l'on partage : une ligne par élément, ses accès dans une fenêtre.
	import { ExternalLink, FolderOpen, Share2 } from '@lucide/svelte';
	import { api, openFile, thumbOf } from './api.js';
	import { display } from './people.svelte.js';
	import FileList from './FileList.svelte';
	import Modal from './Modal.svelte';
	import PageHead from './PageHead.svelte';
	import ShareRow from './ShareRow.svelte';

	let { navigate } = $props();
	let shares = $state(null);
	let error = $state('');
	let managed = $state(null); // clé de l'élément dont on gère les accès

	async function load() {
		try {
			shares = await api('GET', '/shares');
			error = '';
		} catch (e) {
			error = e.message;
		}
	}
	load();

	const states = {
		expired: t('share.state_expired'),
		trashed: t('share.state_trashed'),
		broken: t('share.state_broken'),
		suspended: t('share.state_suspended')
	};
	const parent = (p) => p.split('/').slice(0, -1).join('/');
	const items = $derived.by(() => {
		const groups = new Map();
		for (const s of shares ?? []) {
			const key = `${s.spaceId}/${s.path}`;
			groups.set(key, [...(groups.get(key) ?? []), s]);
		}
		return [...groups].map(([key, list]) => {
			// Un partage expiré n'empêche pas d'ouvrir l'élément : il suffit qu'un autre soit actif.
			const live = list.find((s) => s.state === 'active');
			const { path, dir, spaceId } = list[0];
			const name = path.split('/').pop() || spaceName(list[0].spaceName);
			const item = { key, list, live, path, dir, name, space: String(spaceId), size: live?.size, modified: live?.modified };
			return {
				...item,
				sub: t('shares.with', { names: list.map((s) => (s.target ? (s.group ? s.target : display(s.target)) : t('share.public_link').toLowerCase())).join(', ') }),
				warn: [...new Set(list.map((s) => states[s.state]).filter(Boolean))].join(' · '),
				thumb: live ? thumbOf(String(spaceId), path, item) : ''
			};
		});
	});
	const current = $derived(items.find((it) => it.key === managed));

	function open(it) {
		if (!it.live) managed = it.key;
		else if (it.dir) navigate({ view: 'files', space: it.space, path: it.path });
		else openFile(it.space, it.path, it.name);
	}
	const actions = (it) => [
		it.live && { label: t('common.open'), icon: ExternalLink, run: () => open(it) },
		{ label: t('shares.manage'), icon: Share2, quick: true, run: () => (managed = it.key) },
		it.live && { label: t('search.open_folder'), icon: FolderOpen, run: () => navigate({ view: 'files', space: it.space, path: parent(it.path) }) }
	];
</script>

<PageHead title={t('nav.my_shares')} />
{#if error}<p class="error" role="alert">{error}</p>{/if}
{#if items.length}
	<FileList {items} onopen={open} {actions} />
{:else if shares}
	<p class="muted">{t('shares.none')}</p>
{/if}

{#if current}
	<Modal title={t('files.shares_title', { name: current.name })} onclose={() => (managed = null)}>
		{#each current.list as share (share.id)}<ShareRow {share} onchange={load} />{/each}
	</Modal>
{/if}
