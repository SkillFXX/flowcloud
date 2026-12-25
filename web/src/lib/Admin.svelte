<script>
	import { t } from './i18n.svelte.js';
	// Administration : des rubriques à gauche, une seule à la fois. Les réglages forment un tout, enregistré par la
	// barre du bas : on peut donc passer d'une rubrique à l'autre sans rien perdre.
	import { onMount } from 'svelte';
	import { beforeNavigate } from '$app/navigation';
	import { CircleArrowUp, FileText, HardDrive, KeyRound, LayoutDashboard, Mail, Search, Sparkles, User, Users } from '@lucide/svelte';
	import { api, formatSize } from './api.js';
	import AdminUsers from './AdminUsers.svelte';
	import AdminGroups from './AdminGroups.svelte';
	import AdminSettings from './AdminSettings.svelte';
	import ModuleState from './ModuleState.svelte';

	let { me, tab, navigate, onchange } = $props();

	const menu = [
		{ items: [['', t('admin.overview'), LayoutDashboard]] },
		{ label: t('admin.people'), items: [['users', t('admin.users'), User], ['groups', t('settings.groups'), Users]] },
		{
			label: t('admin.features'),
			items: [
				['documents', t('admin.documents'), FileText],
				['search', t('search.title'), Search],
				['ai', t('module.ai'), Sparkles],
				['mail', t('admin.mail'), Mail],
				['access', t('admin.access'), KeyRound]
			]
		},
		{ label: t('admin.system'), items: [['storage', t('admin.storage'), HardDrive], ['updates', t('processing.updates'), CircleArrowUp]] }
	];
	const all = menu.flatMap((g) => g.items);
	const current = $derived(all.find(([id]) => id === tab) ?? all[0]);
	const go = (id) => navigate({ view: 'admin', ...(id && { tab: id }) });

	let settings = $state(null);
	let saved = $state(''); // réglages enregistrés, pour savoir s'il reste des modifications
	let modules = $state({});
	let services = $state([]); // installés sur le serveur
	let queue = $state({ documents: 0, failed: 0, meaning: 0 });
	let users = $state([]);
	let message = $state({ text: '', error: false });
	const dirty = $derived(!!settings && JSON.stringify(settings) !== saved);
	const notify = (text, error = false) => (message = { text, error });

	// Module, rubrique, nom.
	const overview = [
		['office', 'documents', t('module.office')],
		['draw', 'documents', t('module.draw')],
		['content', 'search', t('module.content')],
		['ai', 'ai', t('module.ai')],
		['mail', 'mail', t('module.mail')],
		['webdav', 'access', t('module.webdav')],
		['turnstile', 'access', t('module.turnstile')]
	];

	async function refresh(reset) {
		const { queue: q, modules: m, services: s, ...rest } = await api('GET', '/settings');
		queue = q;
		modules = m;
		services = s;
		if (!reset) return; // la saisie en cours ne bouge pas
		// Les secrets ne sont jamais renvoyés ; vide : inchangé.
		Object.assign(rest, { turnstileSecret: '', aiKey: '', mailPassword: '' });
		rest.siteURL ||= location.origin; // pour les liens des e-mails
		settings = rest;
		saved = JSON.stringify(rest);
	}

	// Enregistre, puis exécute une action qui dépend des réglages (essai d'e-mail, liste des modèles).
	async function save(then, done = '') {
		try {
			const { turnstileSecretSet, aiKeySet, mailPasswordSet, ...values } = settings;
			await api('PUT', '/settings', values);
			await refresh(true);
			await onchange(); // les fonctions proposées ailleurs dépendent des modules
			await then?.();
			notify(then ? done : t('processing.saved'));
		} catch (e) {
			notify(e.message, true);
		}
	}

	$effect(() => {
		tab;
		notify('');
	});
	onMount(() => {
		const fail = (e) => notify(e.message, true);
		refresh(true).catch(fail);
		api('GET', '/users').then((u) => (users = u), fail);
		const timer = setInterval(() => refresh().catch(() => {}), 4000);
		return () => clearInterval(timer);
	});
	beforeNavigate(({ to, willUnload, cancel }) => {
		if (!dirty || to?.url.searchParams.get('view') === 'admin') return;
		if (willUnload || !confirm(t('admin.confirm_leave'))) cancel();
	});
</script>

<h2>{t('settings.admin')}</h2>
<div class="admin">
	<nav aria-label={t('admin.sections')}>
		{#each menu as group}
			{#if group.label}<div class="group muted">{group.label}</div>{/if}
			{#each group.items as [id, label, Icon] (id)}
				<button class={{ active: current[0] === id }} aria-current={current[0] === id ? 'page' : undefined} onclick={() => go(id)}><Icon size={18} />{label}</button>
			{/each}
		{/each}
	</nav>
	<select class="narrow" aria-label={t('admin.sections')} value={current[0]} onchange={(e) => go(e.currentTarget.value)}>
		{#each menu as group}
			{#if group.label}
				<optgroup label={group.label}>{#each group.items as [id, label] (id)}<option value={id}>{label}</option>{/each}</optgroup>
			{:else}
				{#each group.items as [id, label] (id)}<option value={id}>{label}</option>{/each}
			{/if}
		{/each}
	</select>

	<div class="content">
		{#if current[0] === 'users'}
			<AdminUsers {me} {onchange} />
		{:else if current[0] === 'groups'}
			<AdminGroups {onchange} />
		{:else if settings}
			<h3>{current[1]}</h3>
			{#if !current[0]}
				<dl>
					<button class="card" onclick={() => go('users')}><dt>{t('admin.users')}</dt><dd>{users.length}</dd></button>
					<button class="card" onclick={() => go('storage')}><dt>{t('settings.storage_used')}</dt><dd>{formatSize(users.reduce((sum, u) => sum + u.used, 0))}</dd></button>
					<button class="card" onclick={() => go('search')}><dt>{t('processing.documents')}</dt><dd>{queue.documents}</dd></button>
					{#if queue.failed}<button class="card" onclick={() => go('search')}><dt>{t('processing.failed')}</dt><dd>{queue.failed}</dd></button>{/if}
				</dl>
				<h4>{t('admin.features')}</h4>
				<div class="card modules">
					{#each overview as [key, section, label] (key)}
						<button onclick={() => go(section)}><span>{label}</span><ModuleState on={settings[key]} state={modules[key]} /></button>
					{/each}
				</div>
			{:else}
				<form
					onsubmit={(e) => {
						e.preventDefault();
						save();
					}}
				>
					<AdminSettings section={current[0]} {settings} {modules} {services} {queue} {save} {notify} />
					<button hidden aria-hidden="true" tabindex="-1">{t('editor.save')}</button>
				</form>
			{/if}
		{/if}

		{#if message.text}<p class={{ error: message.error }} role="status">{message.text}</p>{/if}
		{#if dirty}
			<div class="card save">
				<span>{t('admin.unsaved')}</span>
				<button onclick={() => (settings = JSON.parse(saved))}>{t('common.cancel')}</button>
				<button class="primary" onclick={() => save()}>{t('editor.save')}</button>
			</div>
		{/if}
	</div>
</div>

<style>
	.admin {
		display: grid;
		grid-template-columns: 14rem minmax(0, 46rem);
		gap: 2rem;
		align-items: start;
	}
	nav {
		display: flex;
		flex-direction: column;
		gap: 0.1rem;
	}
	nav button {
		justify-content: flex-start;
		gap: 0.7rem;
		border: 0;
		font-weight: 400;
		text-align: left;
	}
	nav button.active {
		background: var(--accent-soft);
		color: var(--accent);
		font-weight: 500;
	}
	.group {
		font-size: 0.8rem;
		padding: 0.9rem 0.9rem 0.2rem;
	}
	.narrow {
		display: none;
	}
	.content :global(h3) {
		margin: 0;
		line-height: 2.4rem;
	}
	.content > h3 {
		margin-bottom: 0.8rem;
	}
	.content > :global(header) {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		justify-content: space-between;
		gap: 0.6rem;
		margin-bottom: 0.8rem;
	}
	h4 {
		margin: 1.4rem 0 0.6rem;
	}
	dl {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(10rem, 1fr));
		gap: 0.8rem;
		margin: 0;
	}
	dl button {
		flex-direction: column;
		align-items: flex-start;
		gap: 0.3rem;
		padding: 0.8rem 1rem;
		text-align: left;
	}
	dt {
		font-size: 0.85rem;
		font-weight: 400;
		color: var(--muted);
	}
	dd {
		margin: 0;
		font-size: 1.4rem;
	}
	.modules {
		overflow: hidden;
	}
	.modules button {
		width: 100%;
		justify-content: space-between;
		gap: 1rem;
		padding: 0.7rem 1rem;
		border: 0;
		border-radius: 0;
		border-bottom: 1px solid var(--line);
		font-weight: 400;
		text-align: left;
	}
	.modules button:last-child {
		border-bottom: 0;
	}
	.save {
		position: sticky;
		bottom: 1rem;
		z-index: 5;
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.6rem;
		margin-top: 1rem;
		padding: 0.7rem 1rem;
		border-color: var(--accent);
		box-shadow: 0 6px 20px rgb(0 0 0 / 0.25);
	}
	.save span {
		flex: 1;
	}
	@media (max-width: 62rem) {
		.admin {
			display: flex;
			flex-direction: column;
			align-items: stretch;
			gap: 1rem;
		}
		nav {
			display: none;
		}
		.narrow {
			display: block;
		}
	}
</style>
