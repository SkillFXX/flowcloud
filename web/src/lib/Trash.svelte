<script>
	import { t, spaceName } from './i18n.svelte.js';
	import { RotateCcw, Trash2 } from '@lucide/svelte';
	import FileIcon from './FileIcon.svelte';
	import { api, formatSize, formatDate } from './api.js';
	let { space } = $props();
	let items = $state([]);
	let error = $state('');

	async function refresh() {
		try {
			items = await api('GET', `/spaces/${space.id}/trash`);
		} catch (e) {
			error = e.message;
		}
	}
	$effect(() => {
		space.id;
		items = [];
		error = '';
		refresh();
	});

	async function act(method, url) {
		error = '';
		try {
			await api(method, `/spaces/${space.id}/trash${url && `/${url}`}`);
		} catch (e) {
			error = e.message;
		}
		await refresh();
	}

	function empty() {
		if (confirm(t('trash.confirm_empty', { count: items.length })))
			act('DELETE', '');
	}

	function purge(item) {
		if (confirm(t('trash.confirm_purge', { name: item.path })))
			act('DELETE', item.id);
	}
</script>

<header>
	<h2>{t('trash.title', { name: spaceName(space.name) })}</h2>
	{#if items.length}<button class="danger" onclick={empty}><Trash2 size={17} />{t('trash.empty_action')}</button>{/if}
</header>
{#if error}<p class="error" role="alert">{error}</p>{/if}
<ul class="rows">
	{#each items as item (item.id)}
		<li>
			<FileIcon name={item.path} dir={item.dir} />
			<span class="path">{item.path}</span>
			<span class="muted">{formatSize(item.size)} · {item.expires ? t('trash.expires', { date: formatDate(item.expires) }) : formatDate(item.deleted)}</span>
			<button onclick={() => act('POST', `${item.id}/restore`)}><RotateCcw size={17} />{t('trash.restore')}</button>
			<button class="danger" onclick={() => purge(item)}><Trash2 size={17} />{t('common.delete')}</button>
		</li>
	{:else}
		<li class="muted">{t('trash.is_empty')}</li>
	{/each}
</ul>

<style>
	header {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		justify-content: space-between;
		gap: 0.6rem;
	}
	.path {
		flex: 1;
		min-width: 8rem;
		overflow-wrap: anywhere;
	}
</style>
