<script>
	import { t } from '#lib/i18n.svelte.js';
	import { page } from '$app/state';
	import { Download, ExternalLink, CornerLeftUp } from '@lucide/svelte';
	import Logo from '#lib/Logo.svelte';
	import FileList from '#lib/FileList.svelte';
	import { api, join } from '#lib/api.js';

	const base = $derived(`/public/${encodeURIComponent(page.params.token)}`);
	const path = $derived(page.url.searchParams.get('path') || '');
	let info = $state(null);
	let entries = $state([]);
	let password = $state('');
	let error = $state('');

	const content = (p, download) => `/api${base}/content?path=${encodeURIComponent(p)}${download ? '&download=1' : ''}`;

	const items = $derived(
		entries.map((e) => {
			const target = join(path, e.name);
			return { ...e, key: e.name, target, href: e.dir ? `?path=${encodeURIComponent(target)}` : content(target, false) };
		})
	);
	const actions = (it) => [{ label: it.dir ? t('files.download_zip') : t('common.download'), icon: Download, href: content(it.target, true), quick: true }];

	async function load() {
		try {
			info = await api('GET', base);
			if (info.dir) entries = await api('GET', `${base}/files?path=${encodeURIComponent(path)}`);
			error = '';
		} catch (e) {
			entries = [];
			error = e.message;
		}
	}
	$effect(() => {
		base;
		path;
		entries = []; // les noms du dossier quitté ne valent plus
		load();
	});

	async function unlock(event) {
		event.preventDefault();
		try {
			await api('POST', `${base}/unlock`, { password });
			await load();
		} catch (e) {
			error = e.message;
		}
	}
</script>

<svelte:head><meta name="robots" content="noindex" /></svelte:head>

<main>
	<h1><Logo /></h1>
	<div class="panel">
	{#if info?.locked}
		<form onsubmit={unlock}>
			<p>{t('public.protected')}</p>
			<input type="password" aria-label={t('common.password')} required bind:value={password} />
			<button class="primary">{t('common.open')}</button>
		</form>
	{:else if info}
		<p class="muted">{t('public.shared_by', { name: info.from })}</p>
		<h2>{info.name}{path ? ` / ${path}` : ''}</h2>
		{#if !info.dir}
			<p><a class="button primary" href={content('', true)}><Download size={17} />{t('common.download')}</a> <a class="button" href={content('', false)} target="_blank"><ExternalLink size={17} />{t('common.open')}</a></p>
		{:else}
			{#if path}<p><a href="?path={encodeURIComponent(path.split('/').slice(0, -1).join('/'))}"><CornerLeftUp size={16} /> {t('public.parent')}</a></p>{/if}
			{#if entries.length}<p><a class="button primary" href={content(path, true)}><Download size={17} />{t('public.download_all')}</a></p>{/if}
			{#if items.length}<FileList {items} {actions} />{:else}<p class="muted">{t('files.empty')}</p>{/if}
		{/if}
	{/if}
	{#if error}<p class="error" role="alert">{error}</p>{/if}
	</div>
</main>

<style>
	main {
		max-width: 52rem;
		margin: 0 auto;
		padding: 1.5rem 1rem;
	}
	h2 {
		overflow-wrap: anywhere;
	}
	form {
		display: flex;
		flex-direction: column;
		gap: 0.7rem;
		max-width: 22rem;
	}
</style>
