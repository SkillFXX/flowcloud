<script>
	import { t } from './i18n.svelte.js';
	// En-tête d'une page de fichiers : titre, précision, boutons de la page, puis liste ou grille.
	import { LayoutGrid, List } from '@lucide/svelte';
	import { listing, toggleView } from './shell.svelte.js';
	let { title, note = '', toggle = true, children } = $props();
	const other = $derived(listing.view === 'grid' ? t('files.view_list') : t('files.view_grid'));
</script>

<header>
	<h2 {title}>{title}</h2>
	<span class="muted" role="status">{note}</span>
	{@render children?.()}
	{#if toggle}
		<button class="icon" title={other} aria-label={other} onclick={toggleView}>{#if listing.view === 'grid'}<List size={19} />{:else}<LayoutGrid size={19} />{/if}</button>
	{/if}
</header>

<style>
	header {
		display: flex;
		align-items: center;
		gap: 0.6rem;
		min-height: 2.4rem;
		margin: 0.5rem 0 0.8rem;
	}
	h2 {
		margin: 0;
		font-size: 1.2rem;
		min-width: 0;
		overflow: hidden;
		white-space: nowrap;
		text-overflow: ellipsis;
	}
	span {
		flex: none;
		margin-right: auto;
		font-size: 0.87rem;
	}
	header > :global(button) {
		flex: none;
	}
</style>
