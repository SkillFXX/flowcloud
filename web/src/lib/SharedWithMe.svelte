<script>
	import { api, contentUrl, openFile } from './api.js';
	let { items, navigate } = $props();

	function open(item) {
		if (item.dir) navigate({ view: 'shared', space: `p${item.id}` });
		else openFile(`p${item.id}`, '', item.name);
	}
</script>

<h2>Partagés avec moi</h2>
<ul>
	{#each items as item (item.id)}
		<li>
			<button class="link name" onclick={() => open(item)}>{item.dir ? '📁' : '📄'} {item.name}</button>
			<span class="muted">de {item.from} · {item.canWrite ? 'modification' : 'lecture'}</span>
			<a class="button" href={contentUrl(`p${item.id}`, '', true)}>{item.dir ? 'Télécharger en ZIP' : 'Télécharger'}</a>
		</li>
	{:else}
		<li class="muted">Personne n’a encore partagé d’élément avec vous.</li>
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
	.name {
		flex: 1;
		text-align: left;
		overflow-wrap: anywhere;
	}
</style>
