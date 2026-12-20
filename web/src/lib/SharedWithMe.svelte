<script>
	import { Download } from '@lucide/svelte';
	import FileIcon from './FileIcon.svelte';
	import { api, contentUrl, openFile } from './api.js';
	let { items, navigate } = $props();

	function open(item) {
		if (item.dir) navigate({ view: 'shared', space: `p${item.id}` });
		else openFile(`p${item.id}`, '', item.name);
	}
</script>

<h2>Partagés avec moi</h2>
<ul class="rows">
	{#each items as item (item.id)}
		<li>
			<button class="link name" onclick={() => open(item)}><FileIcon name={item.name} dir={item.dir} />{item.name}</button>
			<span class="muted">de {item.from} · {item.canWrite ? 'modification' : 'lecture'}</span>
			<a class="button" href={contentUrl(`p${item.id}`, '', true)}><Download size={17} />{item.dir ? 'Télécharger en ZIP' : 'Télécharger'}</a>
		</li>
	{:else}
		<li class="muted">Personne n’a encore partagé d’élément avec vous.</li>
	{/each}
</ul>

<style>
	.name {
		flex: 1;
		justify-content: flex-start;
		text-align: left;
		overflow-wrap: anywhere;
	}
</style>
