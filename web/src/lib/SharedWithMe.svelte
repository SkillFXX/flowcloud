<script>
	import { t } from './i18n.svelte.js';
	import { Download, ExternalLink, Pin, PinOff } from '@lucide/svelte';
	import { findPin, togglePin } from './shell.svelte.js';
	import { display } from './people.svelte.js';
	import { contentUrl, openFile, thumbOf } from './api.js';
	import FileList from './FileList.svelte';
	import PageHead from './PageHead.svelte';

	let { items, navigate } = $props();
	const list = $derived(
		items.map((it) => ({
			...it,
			key: it.id,
			space: `p${it.id}`,
			sub: `${t('shared.from', { name: display(it.from) })} · ${it.canWrite ? t('share.can_edit') : t('share.can_read')}`,
			thumb: thumbOf(`p${it.id}`, '', it)
		}))
	);
	const open = (it) => (it.dir ? navigate({ view: 'shared', space: it.space }) : openFile(it.space, '', it.name));

	function actions(it) {
		const pinned = !!findPin(it.space, '');
		return [
			{ label: t('common.open'), icon: ExternalLink, run: () => open(it) },
			{ label: it.dir ? t('files.download_zip') : t('common.download'), icon: Download, href: contentUrl(it.space, '', true), quick: true },
			it.dir && { label: pinned ? t('files.unpin') : t('files.pin'), icon: pinned ? PinOff : Pin, run: () => togglePin(it.space, '') }
		];
	}
</script>

<PageHead title={t('shared.title')} />
{#if list.length}
	<FileList items={list} onopen={open} {actions} />
{:else}
	<p class="muted">{t('shared.empty')}</p>
{/if}
