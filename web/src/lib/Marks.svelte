<script>
	import { t } from './i18n.svelte.js';
	// Récents ou favoris, selon kind.
	import { api } from './api.js';
	import FileRows from './FileRows.svelte';

	let { kind, navigate } = $props();
	let items = $state(null);
	let error = $state('');

	async function load() {
		const asked = kind;
		try {
			const list = await api('GET', asked === 'recent' ? '/recent' : '/favorites');
			if (asked === kind) items = list;
			error = '';
		} catch (e) {
			error = e.message;
		}
	}
	$effect(() => {
		kind;
		items = null;
		load();
	});
</script>

<h2>{kind === 'recent' ? t('nav.recent') : t('nav.favorites')}</h2>
{#if error}<p class="error" role="alert">{error}</p>{/if}
{#if items?.length}
	<FileRows {items} {navigate} onchange={load} />
{:else if items}
	<p class="muted">{kind === 'recent' ? t('marks.no_recent') : t('marks.no_favorites')}</p>
{/if}
