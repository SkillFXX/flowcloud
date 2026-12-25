<script>
	import { t } from './i18n.svelte.js';
	// Récents ou favoris, selon kind.
	import { api } from './api.js';
	import { itemActions, openItem, toItem } from './items.js';
	import FileList from './FileList.svelte';
	import PageHead from './PageHead.svelte';

	let { kind, navigate } = $props();
	let items = $state(null);
	let error = $state('');

	async function load() {
		const asked = kind;
		const list = await api('GET', asked === 'recent' ? '/recent' : '/favorites');
		if (asked === kind) items = list.map(toItem);
	}
	async function run(action) {
		error = '';
		try {
			await action?.();
		} catch (e) {
			error = e.message;
		}
		await load().catch((e) => (error = e.message));
	}
	$effect(() => {
		kind;
		items = null;
		run();
	});
</script>

<PageHead title={kind === 'recent' ? t('nav.recent') : t('nav.favorites')} />
{#if error}<p class="error" role="alert">{error}</p>{/if}
{#if items?.length}
	<FileList {items} onopen={(it) => openItem(it, navigate)} actions={(it) => itemActions(it, { navigate, run })} />
{:else if items}
	<p class="muted">{kind === 'recent' ? t('marks.no_recent') : t('marks.no_favorites')}</p>
{/if}
