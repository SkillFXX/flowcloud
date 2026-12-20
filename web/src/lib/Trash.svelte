<script>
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
		if (confirm(`Supprimer définitivement les ${items.length} élément(s) de la corbeille ? Cette action est irréversible.`))
			act('DELETE', '');
	}

	function purge(item) {
		if (confirm(`Supprimer définitivement « ${item.path} » ? Cette action est irréversible.`))
			act('DELETE', item.id);
	}
</script>

<header>
	<h2>Corbeille — {space.name}</h2>
	{#if items.length}<button class="danger" onclick={empty}><Trash2 size={17} />Vider la corbeille</button>{/if}
</header>
{#if error}<p class="error" role="alert">{error}</p>{/if}
<ul class="rows">
	{#each items as item (item.id)}
		<li>
			<FileIcon name={item.path} dir={item.dir} />
			<span class="path">{item.path}</span>
			<span class="muted">{formatSize(item.size)} · {formatDate(item.deleted)}</span>
			<button onclick={() => act('POST', `${item.id}/restore`)}><RotateCcw size={17} />Restaurer</button>
			<button class="danger" onclick={() => purge(item)}><Trash2 size={17} />Supprimer</button>
		</li>
	{:else}
		<li class="muted">La corbeille est vide.</li>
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
