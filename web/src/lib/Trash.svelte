<script>
	import { t, spaceName } from './i18n.svelte.js';
	import { RotateCcw, Trash2 } from '@lucide/svelte';
	import { api, formatDate } from './api.js';
	import FileList from './FileList.svelte';
	import PageHead from './PageHead.svelte';

	let { space } = $props();
	let trash = $state(null);
	let error = $state('');

	const items = $derived(
		(trash ?? []).map((it) => {
			const parts = it.path.split('/');
			const name = parts.pop();
			return {
				key: it.id,
				id: it.id,
				path: it.path,
				name,
				dir: it.dir,
				size: it.size,
				modified: it.deleted,
				sub: [spaceName(space.name), ...parts].join(' / ') + (it.expires ? ` · ${t('trash.expires', { date: formatDate(it.expires) })}` : '')
			};
		})
	);

	async function refresh() {
		try {
			trash = await api('GET', `/spaces/${space.id}/trash`);
		} catch (e) {
			error = e.message;
		}
	}
	$effect(() => {
		space.id;
		trash = null;
		error = '';
		refresh();
	});

	async function act(method, url) {
		error = '';
		try {
			await api(method, `/spaces/${space.id}/trash${url && `/${url}`}`);
		} catch (e) {
			error = e.message;
		}
		await refresh();
	}
	const empty = () => confirm(t('trash.confirm_empty', { count: items.length })) && act('DELETE', '');
	const actions = (it) => [
		{ label: t('trash.restore'), icon: RotateCcw, quick: true, run: () => act('POST', `${it.id}/restore`) },
		{ label: t('trash.delete'), icon: Trash2, danger: true, quick: true, run: () => confirm(t('trash.confirm_purge', { name: it.path })) && act('DELETE', it.id) }
	];
</script>

<PageHead title={t('common.trash')}>
	{#if items.length}<button class="danger" onclick={empty}><Trash2 size={17} />{t('trash.empty_action')}</button>{/if}
</PageHead>
{#if error}<p class="error" role="alert">{error}</p>{/if}
{#if items.length}
	<FileList {items} {actions} />
{:else if trash}
	<p class="muted">{t('trash.is_empty')}</p>
{/if}
