<script>
	import { t, i18n, spaceName } from './i18n.svelte.js';
	// Panneau de droite : propriétés, accès, partages et historique d'un élément.
	import { Share2, X } from '@lucide/svelte';
	import { api, formatSize } from './api.js';
	import FileIcon from './FileIcon.svelte';
	import { display } from './people.svelte.js';
	import Versions from './Versions.svelte';

	let { space, path, name, version, canShare, onshare, onclose, onchange } = $props();
	let tab = $state('details');
	let info = $state(null);
	let shares = $state([]);
	let error = $state('');

	$effect(() => {
		version;
		const [s, p, sharing] = [space.id, path, canShare];
		info = null;
		shares = [];
		error = '';
		(async () => {
			const found = await api('GET', `/spaces/${s}/details?path=${encodeURIComponent(p)}`);
			const list = sharing ? await api('GET', `/spaces/${s}/shares?path=${encodeURIComponent(p)}`) : [];
			if (p !== path) return; // on a changé d'élément entre-temps
			info = found;
			shares = list;
		})().catch((e) => (error = e.message));
	});

	const roles = { viewer: t('share.can_read'), editor: t('share.can_edit'), manager: t('share.manager') };
	const rights = { viewer: t('details.rights_viewer'), editor: t('details.rights_editor'), manager: t('details.rights_manager') };
	const when = (d) => new Date(d).toLocaleString(i18n.locale, { dateStyle: 'medium', timeStyle: 'short' });
	// Les anciens contenus ne se montrent pas à travers un partage.
	const versioned = $derived(!!info && !info.dir && !space.shared);
	$effect(() => {
		if (info && !versioned && tab === 'versions') tab = 'details';
	});
	const parent = $derived(path.split('/').slice(0, -1).join(' / '));

	function sentence(e) {
		const named = e.path === path ? '' : t('details.named', { name: e.path.split('/').pop() });
		return (
			{
				created: t('activity.created', { what: named || t('activity.the_item') }),
				uploaded: t('activity.uploaded', { what: named || t('activity.the_file') }),
				edited: t('activity.edited', { what: named || t('activity.the_document') }),
				moved: t('activity.moved', { what: named || t('activity.the_item'), before: e.detail }),
				trashed: t('activity.trashed', { what: named || t('activity.the_item') }),
				restored: t('activity.restored', { what: named || t('activity.the_item') }),
				shared: t('activity.shared', { what: named || t('activity.the_item'), with: e.detail }),
				'share-updated': t('activity.share_updated', { what: named }),
				unshared: t('activity.unshared', { what: named })
			}[e.action] ?? e.action
		);
	}
</script>

<aside class="details" aria-label={t('details.of', { name })}>
	<header>
		<FileIcon {name} dir={info?.dir} />
		<strong title={name}>{name}</strong>
		<button class="icon" aria-label={t('details.close')} onclick={onclose}><X size={20} /></button>
	</header>
	<nav>
		<button class={{ active: tab === 'details' }} onclick={() => (tab = 'details')}>{t('files.details')}</button>
		<button class={{ active: tab === 'activity' }} onclick={() => (tab = 'activity')}>{t('details.activity')}</button>
		{#if versioned}<button class={{ active: tab === 'versions' }} onclick={() => (tab = 'versions')}>{t('versions.title')}</button>{/if}
	</nav>
	<div class="body">
		{#if error}<p class="error">{error}</p>{/if}
		{#if versioned && tab === 'versions'}
			<Versions {space} {path} {version} canWrite={info.role !== 'viewer'} {onchange} />
		{:else if info && tab === 'details'}
			<h3>{t('details.info')}</h3>
			<dl>
				<dt>{t('common.type')}</dt>
				<dd>{info.dir ? t('details.folder') : name.includes('.') ? t('details.file_ext', { ext: name.split('.').pop().toUpperCase() }) : t('details.file')}</dd>
				<dt>{t('details.location')}</dt>
				<dd>{spaceName(space.name)}{parent ? ' / ' + parent : ''}</dd>
				<dt>{t('details.size')}</dt>
				<dd>{formatSize(info.size)} ({t('details.bytes', { n: info.size.toLocaleString(i18n.locale) })})</dd>
				{#if info.dir}
					<dt>{t('details.content')}</dt>
					<dd>{t('details.counts', { files: info.files, folders: info.folders })}</dd>
				{/if}
				<dt>{t('details.modified')}</dt>
				<dd>{when(info.modified)}</dd>
				<dt>{t('details.my_rights')}</dt>
				<dd>{rights[info.role]}</dd>
			</dl>

			{#if info.access.length}
				<h3>{t('details.who_access')}</h3>
				<ul>
					{#each info.access as m}<li><span>{display(m.username)}</span><span class="muted">{roles[m.role]}</span></li>{/each}
				</ul>
			{/if}

			{#if canShare}
				<h3>{t('nav.shares')}</h3>
				<ul>
					{#each shares as s (s.id)}
						<li>
							<span>{s.target ? (s.group ? t('details.group', { name: s.target }) : display(s.target)) : t('share.public_link')}{s.inherited ? t('details.via', { path: s.path }) : ''}</span>
							<span class={{ muted: true, error: s.state !== 'active' }}>{s.state !== 'active' ? t('share.inactive') : s.canWrite ? t('share.can_edit') : t('share.can_read')}</span>
						</li>
					{:else}
						<li class="muted">{t('details.no_shares')}</li>
					{/each}
				</ul>
				<button onclick={onshare}><Share2 size={17} />{t('details.manage_shares')}</button>
			{/if}
		{:else if info}
			<ul class="activity">
				{#each info.activity as e}
					<li>
						<span><b>{e.user ? display(e.user) : t('details.someone')}</b> {sentence(e)}</span>
						<span class="muted">{when(e.at)}</span>
					</li>
				{:else}
					<li class="muted">{t('details.no_activity')}</li>
				{/each}
			</ul>
		{:else if !error}
			<p class="muted">{t('common.loading')}</p>
		{/if}
	</div>
</aside>

<style>
	.details {
		display: flex;
		flex-direction: column;
		width: 22rem;
		flex: none;
		min-height: 0;
		background: var(--panel);
		border: 1px solid var(--line);
		border-radius: var(--radius);
		overflow-wrap: anywhere;
	}
	header {
		display: flex;
		align-items: center;
		gap: 0.7rem;
		padding: 0.6rem 0.6rem 0.6rem 1.1rem;
	}
	header strong {
		flex: 1;
		min-width: 0;
		font-weight: 500;
	}
	nav {
		display: grid;
		grid-auto-flow: column;
		grid-auto-columns: 1fr;
		border-bottom: 1px solid var(--line);
	}
	nav button {
		border: 0;
		border-bottom: 2px solid transparent;
		border-radius: 0;
	}
	nav button.active {
		color: var(--accent);
		border-bottom-color: var(--accent);
	}
	.body {
		padding: 0 1.1rem 1.1rem;
		overflow-y: auto;
	}
	h3 {
		font-size: 1rem;
		margin: 1.2rem 0 0.6rem;
	}
	dl {
		margin: 0;
	}
	dt {
		font-weight: 500;
		margin-top: 0.7rem;
	}
	dd {
		margin: 0.1rem 0 0;
		color: var(--muted);
	}
	ul {
		list-style: none;
		margin: 0 0 0.7rem;
		padding: 0;
	}
	li {
		display: flex;
		justify-content: space-between;
		gap: 0.8rem;
		padding: 0.3rem 0;
	}
	.activity li {
		flex-direction: column;
		gap: 0.1rem;
		padding: 0.6rem 0;
		border-bottom: 1px solid var(--line);
	}
	.activity .muted {
		font-size: 0.85rem;
	}
	@media (max-width: 70rem) {
		.details {
			position: fixed;
			z-index: 25;
			top: 0;
			right: 0;
			bottom: 0;
			width: min(24rem, 100vw);
			border-radius: 0;
			box-shadow: -8px 0 30px rgb(0 0 0 / 0.35);
		}
	}
</style>
