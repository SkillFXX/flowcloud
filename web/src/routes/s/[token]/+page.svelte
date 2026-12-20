<script>
	import { t } from '#lib/i18n.svelte.js';
	import { page } from '$app/state';
	import { Download, ExternalLink, CornerLeftUp } from '@lucide/svelte';
	import Logo from '#lib/Logo.svelte';
	import FileIcon from '#lib/FileIcon.svelte';
	import { api, join, formatSize } from '#lib/api.js';

	const base = $derived(`/public/${encodeURIComponent(page.params.token)}`);
	const path = $derived(page.url.searchParams.get('path') || '');
	let info = $state(null);
	let entries = $state([]);
	let password = $state('');
	let error = $state('');

	const content = (p, download) => `/api${base}/content?path=${encodeURIComponent(p)}${download ? '&download=1' : ''}`;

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
			<ul class="rows">
				{#each entries as entry (entry.name)}
					<li>
						{#if entry.dir}
							<a class="name" href="?path={encodeURIComponent(join(path, entry.name))}"><FileIcon name={entry.name} dir />{entry.name}</a>
						{:else}
							<a class="name" href={content(join(path, entry.name), false)} target="_blank"><FileIcon name={entry.name} />{entry.name}</a>
							<span class="muted">{formatSize(entry.size)}</span>
							<a class="button" href={content(join(path, entry.name), true)}>{t('common.download')}</a>
						{/if}
					</li>
				{:else}
					<li class="muted">{t('files.empty')}</li>
				{/each}
			</ul>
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
	.name {
		flex: 1;
		min-width: 0;
		display: flex;
		align-items: center;
		gap: 0.6rem;
		overflow-wrap: anywhere;
		color: inherit;
		text-decoration: none;
	}
</style>
