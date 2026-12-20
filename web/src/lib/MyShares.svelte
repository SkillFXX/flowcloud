<script>
	import { api } from './api.js';
	import ShareRow from './ShareRow.svelte';
	let shares = $state(null);
	let error = $state('');

	async function load() {
		try {
			shares = await api('GET', '/shares');
		} catch (e) {
			error = e.message;
		}
	}
	load();
</script>

<h2>Mes partages</h2>
<p class="muted">Ce que vous avez partagé, et les partages des espaces que vous gérez.</p>
{#if error}<p class="error" role="alert">{error}</p>{/if}
{#each shares ?? [] as share (share.id)}
	<ShareRow {share} onchange={load} label={`${share.dir ? '📁' : '📄'} ${share.spaceName} / ${share.path}`} />
{:else}
	{#if shares}<p class="muted">Aucun partage pour le moment.</p>{/if}
{/each}
