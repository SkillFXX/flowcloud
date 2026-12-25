<script>
	import { t, i18n } from './i18n.svelte.js';
	// Versions précédentes d'un fichier : télécharger, rétablir, supprimer.
	import { Download, RotateCcw, Trash2 } from '@lucide/svelte';
	import { api, formatSize } from './api.js';
	import { display } from './people.svelte.js';

	let { space, path, version, canWrite, onchange } = $props();
	let list = $state(null);
	let error = $state('');
	const base = $derived(`/spaces/${space.id}/versions`);
	const query = $derived(`?path=${encodeURIComponent(path)}`);
	const when = (d) => new Date(d).toLocaleString(i18n.locale, { dateStyle: 'medium', timeStyle: 'short' });

	async function load() {
		const asked = path;
		try {
			const found = await api('GET', base + query);
			if (asked === path) list = found;
		} catch (e) {
			error = e.message;
		}
	}
	$effect(() => {
		version;
		path;
		error = '';
		load();
	});

	async function act(method, url, question) {
		if (!confirm(question)) return;
		try {
			await api(method, base + url + query);
			error = '';
		} catch (e) {
			error = e.message;
		}
		await load();
		if (method === 'POST') onchange();
	}
</script>

{#if error}<p class="error" role="alert">{error}</p>{/if}
<ul>
	{#each list ?? [] as v (v.id)}
		<li>
			<span><b>{when(v.modified)}</b> · {formatSize(v.size)}</span>
			<span class="muted">{v.user ? t('versions.replaced_by', { date: when(v.kept), name: display(v.user) }) : t('versions.replaced', { date: when(v.kept) })}</span>
			<span class="actions">
				{#if canWrite}<button onclick={() => act('POST', `/${v.id}/restore`, t('versions.confirm_restore'))}><RotateCcw size={16} />{t('versions.restore')}</button>{/if}
				<a class="button icon" title={t('common.download')} aria-label={t('common.download')} href={`/api${base}/${v.id}${query}&download=1`}><Download size={17} /></a>
				{#if canWrite}<button class="icon" title={t('common.delete')} aria-label={t('common.delete')} onclick={() => act('DELETE', `/${v.id}`, t('versions.confirm_delete'))}><Trash2 size={17} /></button>{/if}
			</span>
		</li>
	{:else}
		{#if list}<li class="muted">{t('versions.none')}</li>{/if}
	{/each}
</ul>

<style>
	ul {
		list-style: none;
		margin: 0;
		padding: 0;
	}
	li {
		display: flex;
		flex-direction: column;
		gap: 0.2rem;
		padding: 0.7rem 0;
		border-bottom: 1px solid var(--line);
	}
	b {
		font-weight: 500;
	}
	.muted {
		font-size: 0.85rem;
	}
	.actions {
		display: flex;
		align-items: center;
		gap: 0.3rem;
	}
</style>
