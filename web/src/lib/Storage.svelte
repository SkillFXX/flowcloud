<script>
	import { t } from './i18n.svelte.js';
	// Espace occupé : par type, plus gros fichiers et doublons.
	import { onMount } from 'svelte';
	import { CopyCheck } from '@lucide/svelte';
	import { api, formatSize } from './api.js';
	import { itemActions, openItem, toItem } from './items.js';
	import FileList from './FileList.svelte';
	import PageHead from './PageHead.svelte';

	let { navigate, onchange } = $props();
	let info = $state(null);
	let dup = $state(null);
	let error = $state('');
	let timer;

	const labels = {
		document: t('search.type_document'), sheet: t('search.type_sheet'), slides: t('search.type_slides'), image: t('search.type_image'),
		video: t('search.type_video'), audio: t('search.type_audio'), archive: t('search.type_archive'), other: t('storage.other')
	};
	const lines = $derived(
		info
			? [
					...info.types.map((x) => ({ label: labels[x.type], size: x.size, count: x.count })),
					{ label: t('storage.trash'), size: info.trash, view: 'trash' },
					{ label: t('storage.versions'), size: info.versions }
				].filter((l) => l.size)
			: []
	);
	const most = $derived(Math.max(1, ...lines.map((l) => l.size)));

	const fail = (e) => (error = e.message);
	const load = async () => {
		info = await api('GET', '/storage/details');
		error = '';
	};
	// Tant que la recherche tourne sur le serveur, on suit son avancement.
	async function poll() {
		clearTimeout(timer);
		dup = await api('GET', '/storage/duplicates');
		if (dup.running) timer = setTimeout(() => poll().catch(fail), 1000);
	}
	const search = () => api('POST', '/storage/duplicates').then(poll).catch(fail);
	const refresh = () => {
		load().catch(fail);
		poll().catch(fail);
		onchange();
	};

	async function run(action) {
		try {
			await action();
			error = '';
		} catch (e) {
			error = e.message;
		}
		refresh();
	}

	onMount(() => {
		load().catch(fail);
		poll().catch(fail);
		return () => clearTimeout(timer);
	});
</script>

<!-- Toujours en liste : ici, c'est la taille qui compte. -->
{#snippet list(items)}
	<FileList items={items.map(toItem)} view="list" onopen={(it) => openItem(it, navigate)} actions={(it) => itemActions(it, { navigate, run, quick: 'trash' })} />
{/snippet}

<PageHead title={t('storage.title')} toggle={false} />
{#if error}<p class="error" role="alert">{error}</p>{/if}
{#if info}
	<h3>{t('storage.by_type')}</h3>
	<ul class="types">
		{#each lines as l}
			<li>
				{#if l.view}<button class="link" onclick={() => navigate({ view: l.view })}>{l.label}</button>{:else}<span>{l.label}</span>{/if}
				<span class="bar"><span style:width="{(100 * l.size) / most}%"></span></span>
				<span class="size">{formatSize(l.size)}</span>
				<span class="muted">{l.count ? t('storage.count', { count: l.count }) : ''}</span>
			</li>
		{:else}
			<li class="muted">{t('storage.empty')}</li>
		{/each}
	</ul>

	<h3>{t('storage.duplicates')}</h3>
	{#if dup?.running}
		<p class="muted">{t('storage.searching', { done: dup.done, total: dup.total })}</p>
	{:else}
		{#if dup?.failed}<p class="error">{t('storage.search_failed')}</p>{/if}
		{#each dup?.groups ?? [] as group (group[0].space + '/' + group[0].path)}
			<p class="group">{t('storage.copies', { count: group.length, size: formatSize(group[0].size) })}</p>
			{@render list(group)}
		{:else}
			{#if dup?.searched && !dup.failed}<p class="muted">{t('storage.no_duplicates')}</p>{/if}
		{/each}
		<button class="search" onclick={search}><CopyCheck size={17} />{t('storage.search_duplicates')}</button>
	{/if}

	{#if info.biggest.length}
		<h3>{t('storage.biggest')}</h3>
		{@render list(info.biggest)}
	{/if}
{/if}

<style>
	h3 {
		margin: 1.6rem 0 0.6rem;
	}
	.types {
		list-style: none;
		margin: 0;
		padding: 0;
		max-width: 46rem;
	}
	.types li {
		display: grid;
		grid-template-columns: minmax(7rem, 11rem) 1fr 5rem 6.5rem;
		align-items: center;
		gap: 0.8rem;
		padding: 0.3rem 0;
	}
	.types button {
		justify-self: start;
		padding: 0;
		font-weight: 400;
	}
	.bar {
		height: 0.55rem;
		border-radius: 999px;
		background: var(--card);
		overflow: hidden;
	}
	.bar span {
		display: block;
		height: 100%;
		min-width: 3px;
		border-radius: 999px;
		background: var(--accent);
	}
	.size {
		text-align: right;
	}
	.types .muted {
		font-size: 0.85rem;
	}
	.search {
		margin-top: 0.8rem;
	}
	.group {
		margin: 1rem 0 0.3rem;
		font-weight: 500;
	}
	@media (max-width: 45rem) {
		.types li {
			grid-template-columns: 7rem 1fr 4.5rem;
		}
		.types .muted {
			display: none;
		}
	}
</style>
