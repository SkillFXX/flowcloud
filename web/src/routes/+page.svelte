<script>
	import { t, spaceName } from '#lib/i18n.svelte.js';
	import Transfers from '#lib/Transfers.svelte';
	import UpdateNotice from '#lib/UpdateNotice.svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import {
		HardDrive, LogOut, Menu as MenuIcon, Plus, Search as SearchIcon, Settings as Settings2, Share2, Trash2,
		UsersRound, House, X, EllipsisVertical, PinOff, Folder, Clock, Star, ShieldCheck
	} from '@lucide/svelte';
	import { api, features, formatSize } from '#lib/api.js';
	import { busy, primary } from '#lib/keys.js';
	import { shell, pins, loadPins, togglePin } from '#lib/shell.svelte.js';
	import Login from '#lib/Login.svelte';
	import Logo from '#lib/Logo.svelte';
	import Menu from '#lib/Menu.svelte';
	import Explorer from '#lib/Explorer.svelte';
	import Trash from '#lib/Trash.svelte';
	import Admin from '#lib/Admin.svelte';
	import Settings from '#lib/Settings.svelte';
	import { display, loadPeople } from '#lib/people.svelte.js';
	import { applyTheme } from '#lib/theme.svelte.js';
	import { setLocale } from '#lib/i18n.svelte.js';
	import Avatar from '#lib/Avatar.svelte';
	import MyShares from '#lib/MyShares.svelte';
	import SharedWithMe from '#lib/SharedWithMe.svelte';
	import Search from '#lib/Search.svelte';
	import Marks from '#lib/Marks.svelte';
	import Storage from '#lib/Storage.svelte';

	let status = $state(null);
	let spaces = $state([]);
	let received = $state(null);
	let disk = $state(null);
	let error = $state('');
	let drawer = $state(false);
	let menu = $state(null);
	let searchInput = $state();

	const params = $derived(page.url.searchParams);
	const view = $derived(params.get('view') || 'files');
	const path = $derived(params.get('path') || '');
	const q = $derived(params.get('q') || '');

	// « Ce dossier » : le dossier affiché et ses sous-dossiers. Proposé dans l'explorateur, et sur la page
	// des résultats d'une recherche déjà limitée à un dossier.
	const hereKey = $derived(view === 'shared' && incoming?.dir ? `p${incoming.id}` : view === 'files' && space ? String(space.id) : '');
	const searchedIn = $derived(params.get('in') || '');
	let where = $state('all');
	$effect(() => {
		where = view === 'search' ? (searchedIn ? 'here' : 'all') : 'all';
	});

	function search(event) {
		event.preventDefault();
		const value = new FormData(event.currentTarget).get('q').trim();
		if (value.length < 2) return;
		const query = { view: 'search', q: value };
		if (where === 'here' && hereKey) Object.assign(query, { in: hereKey, inpath: path });
		else if (where === 'here' && searchedIn) Object.assign(query, { in: searchedIn, inpath: params.get('inpath') || '' });
		goto(`?${new URLSearchParams(query)}`);
	}
	const space = $derived(spaces.find((s) => s.id === Number(params.get('space'))) ?? spaces[0]);

	async function load() {
		try {
			status = await api('GET', '/status');
			features.office = status.office;
			features.content = status.content !== false;
			features.webdav = !!status.webdav;
			features.ai = !!status.ai;
			features.draw = !!status.draw;
			features.mail = !!status.mail;
			features.meaning = !!status.meaning;
			if (status.user) {
				applyTheme(status.user.theme);
				setLocale(status.user.language);
			}
			if (status.user) {
				spaces = await api('GET', '/spaces');
				disk = await api('GET', '/storage');
				await loadPins();
				await loadPeople();
			}
			error = '';
		} catch (e) {
			error = e.message;
		}
	}
	load();

	// Recharge les éléments reçus à chaque navigation : un partage peut apparaître ou disparaître.
	$effect(() => {
		page.url.search;
		drawer = false;
		if (status?.user) {
			api('GET', '/storage').then((d) => (disk = d), () => {});
			api('GET', '/shared-with-me').then((list) => (received = list), () => {}); // une coupure ne doit pas effacer l'interface
			loadPins().catch(() => {});
		}
	});
	const incoming = $derived(received?.find((r) => `p${r.id}` === params.get('space')));

	// L'adresse porte la navigation : le bouton « retour » du navigateur fonctionne.
	function navigate({ view = 'files', space: id = space?.id, path = '', tab }) {
		const q = new URLSearchParams({ view, space: String(id) });
		if (path) q.set('path', path);
		if (tab) q.set('tab', tab);
		goto(`?${q}`);
	}

	// L'administration a été un onglet des paramètres : les anciens liens y mènent toujours.
	const isAdmin = $derived(!!status?.user?.admin && (view === 'admin' || (view === 'settings' && params.get('tab') === 'admin')));
	const isShare = (id) => id.startsWith('p');
	const openPin = (p) => navigate({ view: isShare(p.space) ? 'shared' : 'files', space: p.space, path: p.path });
	// Épingle correspondant au dossier affiché.
	const activePin = $derived(
		(view === 'files' || view === 'shared') && pins.list.find((p) => p.space === (params.get('space') ?? String(space?.id)) && p.path === path)
	);

	function pinMenu(event, p) {
		event.preventDefault();
		menu = { x: event.clientX, y: event.clientY, items: [{ label: t('files.unpin'), icon: PinOff, run: () => togglePin(p.space, p.path) }] };
	}

	async function logout() {
		await api('POST', '/logout');
		location.href = '/';
	}

	function below(event, items) {
		const box = event.currentTarget.getBoundingClientRect();
		menu = { x: box.left, y: box.bottom + 6, items };
	}

	// « / » ou Ctrl+F placent le curseur dans la recherche.
	function keydown(event) {
		if (!searchInput || document.querySelector('dialog[open]')) return;
		const find = primary(event) && event.key.toLowerCase() === 'f';
		if (!find && (event.key !== '/' || busy(event))) return;
		event.preventDefault();
		searchInput.focus();
		searchInput.select();
	}
</script>

<svelte:window onkeydown={keydown} />

{#snippet link(active, Icon, label, onclick)}
	<button class={{ entry: true, active }} aria-current={active ? 'page' : undefined} {onclick}>
		<Icon size={19} /><span>{label}</span>
	</button>
{/snippet}

{#if error}
	<p class="error" style="padding:1rem">{error}</p>
{:else if status && !status.user}
	<Login setup={!status.configured} ondone={load} turnstile={status.turnstile ?? ''} />
{:else if status && space}
	<div class="layout">
		{#if drawer}<div class="veil" role="presentation" onclick={() => (drawer = false)}></div>{/if}
		<aside class={{ open: drawer }}>
			<div class="brand"><Logo /></div>
			<nav aria-label={t('nav.main')}>
				{#each spaces as s}
					{@render link(view === 'files' && space.id === s.id && !activePin, House, spaceName(s.name), () => navigate({ space: s.id }))}
				{/each}
				{@render link(view === 'recent', Clock, t('nav.recent'), () => navigate({ view: 'recent' }))}
				{@render link(view === 'favorites', Star, t('nav.favorites'), () => navigate({ view: 'favorites' }))}
				{#each pins.list as p (p.id)}
					<div class="row pinned" role="presentation" oncontextmenu={(e) => pinMenu(e, p)}>
						{@render link(activePin?.id === p.id, Folder, p.name, () => openPin(p))}
						<button class="icon reveal" aria-label={t('nav.unpin_named', { name: p.name })} title={t('files.unpin')} onclick={() => togglePin(p.space, p.path)}><PinOff size={15} /></button>
					</div>
				{/each}
				<div class="group">{t('nav.shares')}</div>
				{@render link(view === 'shared', UsersRound, t('shared.title'), () => navigate({ view: 'shared' }))}
				{@render link(view === 'shares', Share2, t('nav.my_shares'), () => navigate({ view: 'shares' }))}
				{#if space.role !== 'viewer'}
					<div class="group"></div>
					{@render link(view === 'trash', Trash2, t('common.trash'), () => navigate({ view: 'trash' }))}
				{/if}
				{#if status.user.admin}{@render link(isAdmin, ShieldCheck, t('settings.admin'), () => navigate({ view: 'admin' }))}{/if}
			</nav>
			{#if disk}
				<button class={{ card: true, storage: true, active: view === 'storage' }} onclick={() => navigate({ view: 'storage' })}>
					<strong><HardDrive size={17} />{t('storage.title')}</strong>
					<meter min="0" max={disk.total} value={disk.used} aria-label={t('storage.usage_label')}></meter>
					<span class="muted">{t('storage.used_of', { used: formatSize(disk.used), total: formatSize(disk.total) })}</span>
				</button>
			{/if}
			{#if status.user.admin}<UpdateNotice />{/if}
		</aside>

		<div class="column">
			<header>
				<button class="icon burger" aria-label={t('nav.menu')} onclick={() => (drawer = true)}><MenuIcon size={22} /></button>
				{#if shell.actions.length}
					<button class="primary new" onclick={(e) => below(e, shell.actions)}><Plus size={20} /><span>{t('common.new')}</span></button>
				{/if}
				{#if shell.selection}
					<div class="selection" role="toolbar" aria-label={t('selection.title')}>
						<button class="icon" aria-label={t('selection.cancel')} onclick={shell.selection.clear}><X size={20} /></button>
						<strong>{t('selection.count', { count: shell.selection.count })}</strong>
						<div class="wide">
							{#each shell.selection.actions as a}
								{#if a.href}
									<a class="button icon" title={a.label} aria-label={a.label} href={a.href}><a.icon size={19} /></a>
								{:else}
									<button class={{ icon: true, danger: a.danger }} title={a.label} aria-label={a.label} onclick={a.run}><a.icon size={19} /></button>
								{/if}
							{/each}
						</div>
						<button class="icon narrow" aria-label={t('selection.actions')} onclick={(e) => below(e, shell.selection.actions)}><EllipsisVertical size={19} /></button>
					</div>
				{:else}
				<form class="search" role="search" onsubmit={search}>
					<SearchIcon size={18} />
					<input bind:this={searchInput} type="search" name="q" aria-label={t('search.label')} placeholder={t('search.placeholder')} value={q} />
					{#if hereKey || searchedIn}
						<select aria-label={t('search.where')} bind:value={where}>
							<option value="all">{t('search.everywhere')}</option>
							<option value="here">{t('search.this_folder')}</option>
						</select>
					{/if}
				</form>
				{/if}
				<button
					class="account"
					aria-label={t('nav.account', { name: display(status.user.username) })}
					onclick={(e) =>
						below(e, [
							{ label: t('common.settings'), icon: Settings2, run: () => navigate({ view: 'settings' }) },
							{ label: t('nav.sign_out', { name: display(status.user.username) }), icon: LogOut, run: logout }
						])}><Avatar username={status.user.username} size={2.5} /></button
				>
			</header>
			<main>
				{#if view === 'search' && q}
					<div class="panel"><Search {q} {navigate} scope={searchedIn ? { space: searchedIn, path: params.get('inpath') || '' } : null} /></div>
				{:else if isAdmin}
					<div class="panel"><Admin me={status.user.username} tab={view === 'admin' ? params.get('tab') || '' : ''} {navigate} onchange={load} /></div>
				{:else if view === 'settings'}
					<div class="panel"><Settings user={status.user} tab={params.get('tab')} {navigate} onchange={load} /></div>
				{:else if view === 'shares'}
					<div class="panel"><MyShares {navigate} /></div>
				{:else if view === 'shared' && incoming?.dir}
					{#key incoming.id}
						<Explorer
							space={{ id: `p${incoming.id}`, name: incoming.name, role: incoming.canWrite ? 'editor' : 'viewer', shared: true }}
							{path}
							me={status.user.username}
							navigate={(to) => navigate({ view: 'shared', space: `p${incoming.id}`, ...to })}
						/>
					{/key}
				{:else if view === 'shared'}
					{#if received}<div class="panel"><SharedWithMe items={received} {navigate} /></div>{/if}
				{:else if view === 'recent' || view === 'favorites'}
					<div class="panel"><Marks kind={view} {navigate} /></div>
				{:else if view === 'storage'}
					<div class="panel"><Storage {navigate} onchange={() => api('GET', '/storage').then((d) => (disk = d), () => {})} /></div>
				{:else if view === 'trash' && space.role !== 'viewer'}
					<div class="panel"><Trash {space} /></div>
				{:else}
					<Explorer {space} {path} {navigate} me={status.user.username} />
				{/if}
			</main>
		</div>
	</div>
	{#if menu}<Menu {...menu} onclose={() => (menu = null)} />{/if}
	<Transfers />
{/if}

<style>
	.layout {
		display: grid;
		grid-template-columns: 16.5rem minmax(0, 1fr);
		min-height: 100dvh;
	}
	aside {
		position: sticky;
		top: 0;
		height: 100dvh;
		display: flex;
		flex-direction: column;
		gap: 0.8rem;
		padding: 1rem 0.8rem;
		overflow-y: auto;
	}
	.brand {
		display: flex;
		align-items: center;
		height: 2.8rem;
		padding: 0 0.5rem;
	}
	nav {
		display: flex;
		flex-direction: column;
		gap: 0.1rem;
	}
	.entry {
		justify-content: flex-start;
		gap: 0.9rem;
		border: 0;
		border-radius: 999px;
		padding: 0 1rem;
		font-weight: 400;
		text-align: left;
	}
	.entry span {
		overflow: hidden;
		white-space: nowrap;
		text-overflow: ellipsis;
	}
	.entry.active {
		background: var(--accent-soft);
		font-weight: 500;
	}
	.row {
		display: flex;
		align-items: center;
	}
	.pinned {
		padding-left: 0.9rem;
	}
	.row :global(.entry) {
		flex: 1;
		min-width: 0;
	}
	.reveal {
		opacity: 0;
		color: var(--muted);
	}
	.row:hover .reveal,
	.reveal:focus-visible {
		opacity: 1;
	}
	@media (hover: none) {
		.reveal {
			opacity: 1;
		}
	}
	.group {
		font-size: 0.8rem;
		color: var(--muted);
		padding: 0.9rem 1rem 0.2rem;
	}
	.storage {
		margin-top: auto;
		display: flex;
		flex-direction: column;
		gap: 0.45rem;
		align-items: stretch;
		height: auto;
		text-align: left;
		font-weight: 400;
		padding: 0.8rem 1rem;
		font-size: 0.85rem;
	}
	.storage strong {
		display: flex;
		align-items: center;
		gap: 0.5rem;
		font-weight: 500;
	}
	meter {
		width: 100%;
		height: 0.55rem;
	}
	.column {
		display: flex;
		flex-direction: column;
		min-width: 0;
		padding: 1rem 1rem 1rem 0.2rem;
		gap: 0.8rem;
	}
	header {
		display: flex;
		align-items: center;
		gap: 0.6rem;
		height: 2.8rem;
	}
	.new {
		height: 100%;
		padding: 0 1.3rem;
		border-radius: var(--radius);
	}
	.search {
		display: flex;
		align-items: center;
		gap: 0.6rem;
		height: 100%;
		flex: 0 1 28rem;
		min-width: 0;
		margin-right: auto;
		padding: 0 0.9rem;
		background: var(--panel);
		border: 1px solid var(--line);
		border-radius: var(--radius);
		color: var(--muted);
	}
	.search:focus-within {
		border-color: var(--accent);
	}
	.search input {
		flex: 1;
		min-width: 0;
		min-height: 0;
		border: 0;
		outline: 0;
		background: none;
		/* Sans marge, l'arrondi du champ rogne la première lettre et colle le curseur au bord. */
		padding: 0 0.3rem;
		border-radius: 0;
		color: var(--text);
	}
	.search select {
		flex: none;
		min-height: 0;
		height: 2rem;
		border: 0;
		padding: 0 0.4rem;
		background: var(--card);
		color: var(--text);
		border-radius: 8px;
	}
	.selection {
		display: flex;
		align-items: center;
		gap: 0.4rem;
		height: 100%;
		min-width: 0;
		margin-right: auto;
		padding: 0 0.4rem;
		background: var(--panel);
		border: 1px solid var(--line);
		border-radius: var(--radius);
		white-space: nowrap;
	}
	.wide {
		display: flex;
		gap: 0.2rem;
	}
	.narrow {
		display: none;
	}
	@media (max-width: 55rem) {
		.wide {
			display: none;
		}
		.narrow {
			display: inline-flex;
		}
	}
	.account {
		width: 2.5rem;
		height: 2.5rem;
		padding: 0;
		flex: none;
		border: 0;
		border-radius: 999px;
		background: none;
	}
	main {
		flex: 1;
		display: flex;
		flex-direction: column;
		min-width: 0;
	}
	.burger {
		display: none;
	}
	.veil {
		position: fixed;
		inset: 0;
		z-index: 19;
		background: rgb(0 0 0 / 0.5);
	}
	@media (max-width: 55rem) {
		.layout {
			display: block;
		}
		aside {
			position: fixed;
			left: 0;
			z-index: 20;
			width: min(18rem, 85vw);
			background: var(--bg);
			transform: translateX(-102%);
			visibility: hidden;
			transition: transform 0.2s, visibility 0.2s;
		}
		aside.open {
			transform: none;
			visibility: visible;
		}
		.burger {
			display: inline-flex;
		}
		.column {
			padding: 0.6rem;
			min-height: 100dvh;
		}
		header {
			gap: 0.3rem;
		}
		.new {
			position: fixed;
			right: 1rem;
			bottom: 1rem;
			z-index: 15;
			height: 3.5rem;
			box-shadow: 0 6px 20px rgb(0 0 0 / 0.35);
		}
		.new span {
			display: none;
		}
		.search {
			flex: 1;
		}
	}
</style>
