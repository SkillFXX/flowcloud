<script>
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
			await api(method, `/spaces/${space.id}/trash/${url}`);
		} catch (e) {
			error = e.message;
		}
		await refresh();
	}

	function purge(item) {
		if (confirm(`Supprimer définitivement « ${item.path} » ? Cette action est irréversible.`))
			act('DELETE', item.id);
	}
</script>

<h2>Corbeille — {space.name}</h2>
{#if error}<p class="error" role="alert">{error}</p>{/if}
<ul>
	{#each items as item (item.id)}
		<li>
			<span class="path">{item.dir ? '📁' : '📄'} {item.path}</span>
			<span class="muted">{formatSize(item.size)} · {formatDate(item.deleted)}</span>
			<button onclick={() => act('POST', `${item.id}/restore`)}>Restaurer</button>
			<button class="danger" onclick={() => purge(item)}>Supprimer</button>
		</li>
	{:else}
		<li class="muted">La corbeille est vide.</li>
	{/each}
</ul>

<style>
	ul {
		list-style: none;
		padding: 0;
		background: var(--panel);
		border: 1px solid var(--line);
		border-radius: 12px;
	}
	li {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.7rem;
		padding: 0.6rem 0.8rem;
		border-bottom: 1px solid var(--line);
	}
	li:last-child {
		border-bottom: 0;
	}
	.path {
		flex: 1;
		overflow-wrap: anywhere;
	}
</style>
