<script>
	import { t } from './i18n.svelte.js';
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

<h2>{t('nav.my_shares')}</h2>
<p class="muted">{t('shares.help')}</p>
{#if error}<p class="error" role="alert">{error}</p>{/if}
{#each shares ?? [] as share (share.id)}
	<ShareRow {share} onchange={load} label={`${share.spaceName} / ${share.path}`} />
{:else}
	{#if shares}<p class="muted">{t('shares.none')}</p>{/if}
{/each}
