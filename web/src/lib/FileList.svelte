<script>
	import { t } from './i18n.svelte.js';
	// La seule présentation des fichiers et dossiers, en liste ou en grille. Chaque page donne ses éléments et ses actions.
	//
	// items   : { key, name, dir, size, modified } et, au choix : thumb (adresse), sub (texte sous le nom), warn (alerte),
	//           snippet et title (morceaux { text, hit }), starred, href (lien au lieu de onopen), onshared (partagé : ouvrir)
	// actions : (item) => entrées du menu « ⋯ » et du clic droit ; avec quick, aussi un bouton sur la ligne
	// selected, ontoggle : sélection, si la page en propose une
	// row     : (item) => attributs de l'élément (glisser-déposer)
	import { Check, EllipsisVertical, Share2, Star } from '@lucide/svelte';
	import { formatDate, formatSize } from './api.js';
	import { listing } from './shell.svelte.js';
	import FileIcon from './FileIcon.svelte';
	import Menu from './Menu.svelte';

	let { items, view = listing.view, actions = () => [], onopen, selected = [], ontoggle, row } = $props();
	let menu = $state(null);

	const folders = $derived(items.filter((i) => i.dir));
	const files = $derived(items.filter((i) => !i.dir));
	// Dossiers d'abord ; les titres ne servent que s'il y a les deux.
	const groups = $derived([
		[t('files.folders'), folders],
		[t('files.files'), files]
	]);

	function showMenu(event, item) {
		const entries = actions(item).filter(Boolean);
		if (!entries.length) return;
		event.preventDefault();
		event.stopPropagation();
		const box = event.currentTarget.getBoundingClientRect();
		const keyboard = !event.clientX && !event.clientY;
		menu = { x: keyboard ? box.left : event.clientX, y: keyboard ? box.bottom : event.clientY, items: entries };
	}

	// Toute la carte ouvre l'élément. Ctrl ou Maj, ou une sélection en cours : ajoute à la sélection.
	function clicked(event, item) {
		if (event.target.closest('a, .act')) return;
		if (ontoggle && (event.ctrlKey || event.metaKey || event.shiftKey || selected.length)) ontoggle(item);
		else if (item.href) event.currentTarget.querySelector('a.name').click();
		else onopen?.(item);
	}
	const ready = (event) => event.currentTarget.parentElement.classList.add('ready');
	const failed = (event) => event.currentTarget.remove();
</script>

{#snippet text(parts)}{#each parts as part}{#if part.hit}<mark>{part.text}</mark>{:else}{part.text}{/if}{/each}{/snippet}

{#snippet symbol(item)}
	<FileIcon name={item.name} dir={item.dir} />
	{#if view === 'list' && item.thumb}<img src={item.thumb} alt="" loading="lazy" draggable="false" onload={ready} onerror={failed} />{/if}
{/snippet}

{#snippet card(item)}
	{const extra = $derived(row?.(item) ?? {})}
	{const picked = $derived(selected.includes(item.key))}
	{const entries = $derived(actions(item).filter(Boolean))}
	<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions (le nom est un bouton) -->
	<li {...extra} class={['item', { selected: picked }, extra.class]} data-key={item.key} onclick={(e) => clicked(e, item)} oncontextmenu={(e) => showMenu(e, item)}>
		<div class="head">
			{#if ontoggle}
				<button class={{ act: true, symbol: true, on: picked }} role="checkbox" aria-checked={picked} aria-label={t('files.select_name', { name: item.name })} onclick={() => ontoggle(item)}>
					{#if picked}<Check size={16} />{:else}{@render symbol(item)}{/if}
				</button>
			{:else}
				<span class="symbol">{@render symbol(item)}</span>
			{/if}
			<div class="what">
				{#if item.href}
					<a class="name" title={item.name} href={item.href} target={item.dir ? undefined : '_blank'}>{item.name}</a>
				{:else if onopen}
					<button class="name" title={item.name}>{@render text(item.title ?? [{ text: item.name }])}</button>
				{:else}
					<span class="name" title={item.name}>{item.name}</span>
				{/if}
				{#if item.sub}<span class="sub" title={item.sub}>{item.sub}</span>{/if}
				{#if item.warn}<span class="sub error" title={item.warn}>{item.warn}</span>{/if}
				{#if item.snippet && view === 'list'}<span class="snippet">{@render text(item.snippet)}</span>{/if}
			</div>
			{#if item.starred}<span class="star" title={t('nav.favorites')}><Star size={15} fill="currentColor" /></span>{/if}
			{#if item.onshared}
				<button class="act icon" title={t('files.see_shares')} aria-label={t('files.shares_of', { name: item.name })} onclick={item.onshared}><Share2 size={16} /></button>
			{/if}
			<span class="meta size">{item.dir || item.size == null ? '' : formatSize(item.size)}</span>
			<span class="meta date">{item.modified ? formatDate(item.modified) : ''}</span>
			{#each entries.filter((a) => a.quick) as action}
				{#if action.href}
					<a class="button icon quick" title={action.label} aria-label={action.label} href={action.href}><action.icon size={17} /></a>
				{:else}
					<button class="act icon quick" title={action.label} aria-label={action.label} onclick={action.run}><action.icon size={17} /></button>
				{/if}
			{/each}
			{#if entries.length}
				<button class="act icon" aria-label={t('files.actions_on', { name: item.name })} onclick={(e) => showMenu(e, item)}><EllipsisVertical size={18} /></button>
			{/if}
		</div>
		{#if view === 'grid' && !item.dir}
			<div class="preview">
				<FileIcon name={item.name} size={52} />
				{#if item.thumb}<img src={item.thumb} alt="" loading="lazy" draggable="false" onload={ready} onerror={failed} />{/if}
			</div>
		{/if}
	</li>
{/snippet}

{#each groups as [title, list] (title)}
	{#if list.length}
		{#if folders.length && files.length}<h3>{title}</h3>{/if}
		<ul class={view}>
			{#each list as item (item.key)}{@render card(item)}{/each}
		</ul>
	{/if}
{/each}

{#if menu}<Menu {...menu} onclose={() => (menu = null)} />{/if}

<style>
	h3 {
		font-size: 0.95rem;
		margin: 0.9rem 0 0.6rem;
	}
	ul {
		list-style: none;
		margin: 0;
		padding: 0;
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(13rem, 1fr));
		gap: 0.8rem;
	}
	ul.list {
		display: flex;
		flex-direction: column;
		gap: 0.15rem;
	}
	.item {
		min-width: 0;
		border: 1px solid transparent;
		border-radius: var(--radius);
		user-select: none;
		cursor: pointer;
	}
	.grid .item {
		background: var(--card);
	}
	.list .item {
		border-radius: 8px;
	}
	.item:hover {
		background: var(--hover);
	}
	.item.selected {
		background: var(--accent-soft);
		border-color: var(--accent);
	}
	.list .item.selected {
		border-color: transparent;
	}
	.item:global(.moving) {
		opacity: 0.45;
	}
	.item:global(.over) {
		outline: 2px solid var(--accent);
		background: var(--accent-soft);
	}
	.head {
		display: flex;
		align-items: center;
		gap: 0.2rem;
		min-height: 3rem;
		padding: 0.25rem 0.35rem;
	}
	.head button,
	.head .button {
		border: 0;
		background: none;
	}
	.symbol {
		position: relative;
		display: grid;
		place-items: center;
		flex: none;
		width: 2.4rem;
		height: 2.4rem;
		padding: 0;
		border-radius: 7px;
		overflow: hidden;
	}
	.symbol.on {
		color: var(--accent);
	}
	.what {
		flex: 1;
		min-width: 0;
		display: flex;
		flex-direction: column;
		align-items: flex-start;
		gap: 0.1rem;
		padding: 0 0.3rem;
	}
	.name,
	.sub {
		display: block;
		max-width: 100%;
		overflow: hidden;
		white-space: nowrap;
		text-overflow: ellipsis;
	}
	.name {
		min-height: 0;
		padding: 0;
		line-height: 1.5;
		font-weight: 400;
		text-align: left;
		text-decoration: none;
		color: inherit;
	}
	.sub,
	.meta {
		font-size: 0.85rem;
	}
	.sub:not(.error),
	.meta {
		color: var(--muted);
	}
	.snippet {
		display: -webkit-box;
		-webkit-box-orient: vertical;
		-webkit-line-clamp: 2;
		line-clamp: 2;
		overflow: hidden;
		overflow-wrap: anywhere;
		margin-top: 0.15rem;
		font-size: 0.87rem;
		line-height: 1.4;
		color: var(--muted);
	}
	mark {
		background: none;
		color: var(--accent);
		font-weight: 600;
	}
	.star {
		display: inline-flex;
		flex: none;
		color: var(--accent);
	}
	.icon {
		width: 2rem;
		color: var(--muted);
	}
	.meta {
		flex: none;
		white-space: nowrap;
		text-align: right;
	}
	.size {
		min-width: 5rem;
	}
	.date {
		width: 7.5rem;
		padding-right: 0.4rem;
	}
	.grid .meta,
	.grid .quick {
		display: none;
	}
	.preview {
		position: relative;
		display: grid;
		place-items: center;
		aspect-ratio: 4 / 3;
		margin: 0 0.35rem 0.35rem;
		border-radius: 9px;
		overflow: hidden;
		background: var(--panel);
	}
	/* L'icône ne sert que tant que l'aperçu manque : derrière une image transparente, elle resterait visible. */
	.item :global(.ready:has(img) svg) {
		display: none;
	}
	img {
		position: absolute;
		inset: 0;
		width: 100%;
		height: 100%;
		object-fit: cover;
	}
	@media (max-width: 40rem) {
		ul {
			grid-template-columns: repeat(2, minmax(0, 1fr));
			gap: 0.5rem;
		}
		.grid .symbol {
			width: 2rem;
		}
		.list .date,
		.list .quick {
			display: none;
		}
		.list .size {
			min-width: 0;
		}
	}
</style>
