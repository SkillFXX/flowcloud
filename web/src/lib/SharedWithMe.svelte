<script>
	import { t } from './i18n.svelte.js';
	import { Download, Pin, PinOff, ExternalLink, EllipsisVertical, Eye, Pencil } from '@lucide/svelte';
	import { findPin, togglePin } from './shell.svelte.js';
	import FileIcon from './FileIcon.svelte';
	import Menu from './Menu.svelte';
	import { display } from './people.svelte.js';
	import { contentUrl, openFile } from './api.js';
	let { items, navigate } = $props();
	let menu = $state(null);

	function open(item) {
		if (item.dir) navigate({ view: 'shared', space: `p${item.id}` });
		else openFile(`p${item.id}`, '', item.name);
	}

	function showMenu(event, item) {
		event.preventDefault();
		const box = event.currentTarget.getBoundingClientRect();
		const keyboard = !event.clientX && !event.clientY;
		const pinned = !!findPin(`p${item.id}`, '');
		menu = {
			x: keyboard ? box.left : event.clientX,
			y: keyboard ? box.bottom : event.clientY,
			items: [
				{ label: t('common.open'), icon: ExternalLink, run: () => open(item) },
				{ separator: true },
				{ label: item.dir ? t('files.download_zip') : t('common.download'), icon: Download, href: contentUrl(`p${item.id}`, '', true) },
				item.dir && { label: pinned ? t('files.unpin') : t('files.pin'), icon: pinned ? PinOff : Pin, run: () => togglePin(`p${item.id}`, '') }
			]
		};
	}
</script>

<h2>{t('shared.title')}</h2>
{#if items.length}
	<ul>
		{#each items as item (item.id)}
			<li class="item" oncontextmenu={(e) => showMenu(e, item)}>
				<FileIcon name={item.name} dir={item.dir} size={22} />
				<button class="name" onclick={() => open(item)}>
					<span class="title">{item.name}</span>
					<span class="muted from">{t('shared.from', { name: display(item.from) })}</span>
				</button>
				<span class="perm muted">
					{#if item.canWrite}<Pencil size={14} />{t('share.can_edit')}{:else}<Eye size={14} />{t('share.can_read')}{/if}
				</span>
				<button class="icon small" aria-label={t('files.actions_on', { name: item.name })} onclick={(e) => showMenu(e, item)}><EllipsisVertical size={18} /></button>
			</li>
		{/each}
	</ul>
{:else}
	<p class="muted">{t('shared.empty')}</p>
{/if}

{#if menu}<Menu {...menu} onclose={() => (menu = null)} />{/if}

<style>
	ul {
		list-style: none;
		margin: 0;
		padding: 0;
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(18rem, 1fr));
		gap: 0.8rem;
	}
	.item {
		display: flex;
		align-items: center;
		gap: 0.6rem;
		min-width: 0;
		padding: 0.5rem 0.6rem 0.5rem 0.9rem;
		background: var(--card);
		border: 1px solid transparent;
		border-radius: var(--radius);
	}
	.item:hover {
		background: var(--hover);
	}
	.name {
		flex: 1;
		min-width: 0;
		display: flex;
		flex-direction: column;
		align-items: flex-start;
		gap: 0.1rem;
		border: 0;
		background: none;
		padding: 0.2rem 0;
		text-align: left;
		font-weight: 400;
	}
	.title,
	.from {
		max-width: 100%;
		overflow: hidden;
		white-space: nowrap;
		text-overflow: ellipsis;
	}
	.from {
		font-size: 0.82rem;
	}
	.perm {
		display: flex;
		align-items: center;
		gap: 0.3rem;
		font-size: 0.82rem;
		white-space: nowrap;
	}
	.icon.small {
		width: 2rem;
		border: 0;
		background: none;
		color: var(--muted);
	}
	@media (max-width: 40rem) {
		.perm {
			display: none;
		}
	}
</style>
