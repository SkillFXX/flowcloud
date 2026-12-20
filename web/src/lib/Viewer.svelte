<script>
	import { t, i18n } from './i18n.svelte.js';
	import { ArrowLeft, ChevronLeft, ChevronRight, Download, FolderPlus, Info, Pencil, Send, Trash2 } from '@lucide/svelte';
	import InfoEditor from './InfoEditor.svelte';
	import PhotoActions from './PhotoActions.svelte';

	let { item, space, spaces, hasPrevious, hasNext, onmove, onclose, onremove, onchange } = $props();
	let dialog = $state(null); // 'edit', 'album' ou 'transfer'
	const canWrite = $derived(space.role !== 'viewer');
	let info = $state(false);
	let error = $state('');
	let touch = null;
	const open = (node) => node.showModal();
	const name = $derived(item?.path.split('/').pop() ?? '');

	function key(e) {
		if (e.target.tagName === 'VIDEO') return;
		if (e.key === 'ArrowLeft') onmove(-1);
		if (e.key === 'ArrowRight') onmove(1);
	}

	function swiped(e) {
		if (touch === null) return;
		const dx = e.changedTouches[0].clientX - touch;
		touch = null;
		if (Math.abs(dx) > 60) onmove(dx > 0 ? -1 : 1);
	}

	async function remove() {
		if (!confirm(t('viewer.confirm_trash', { name }))) return;
		try {
			await onremove(item);
			error = '';
		} catch (e) {
			error = e.message;
		}
	}
</script>

<dialog {@attach open} {onclose} onkeydown={key}>
	<header>
		<button class="icon" aria-label={t('common.back')} title={t('common.back')} onclick={onclose}><ArrowLeft size={22} /></button>
		<span>{name}</span>
		{#if item}
			<button onclick={() => (info = !info)}><Info size={17} />{t('viewer.info')}</button>
			{#if canWrite && item.writable && !item.pending}<button onclick={() => (dialog = 'edit')}><Pencil size={17} />{t('common.edit')}</button>{/if}
			{#if canWrite}<button onclick={() => (dialog = 'album')}><FolderPlus size={17} />{t('viewer.album')}</button>{/if}
			<button onclick={() => (dialog = 'transfer')}><Send size={17} />{t('viewer.to')}</button>
			<a class="button" href="/api/media/{item.id}/original?download=1"><Download size={17} />{t('common.download')}</a>
			{#if canWrite}<button class="danger" onclick={remove}><Trash2 size={17} />{t('common.trash')}</button>{/if}
		{/if}
	</header>
	{#if error}<p class="error">{error}</p>{/if}
	<div class="stage" role="presentation" ontouchstart={(e) => (touch = e.touches.length === 1 ? e.touches[0].clientX : null)} ontouchend={swiped}>
		{#key item?.id}
			{#if !item}
				<p>{t('common.loading')}</p>
			{:else if item.pending && !item.video}
				<p>{t('viewer.processing')}</p>
			{:else if item.video}
				<!-- svelte-ignore a11y_media_has_caption -->
				<video src="/api/media/{item.id}/video?v={item.v}" poster="/api/media/{item.id}/preview?v={item.v}" controls autoplay playsinline></video>
			{:else}
				<img src="/api/media/{item.id}/preview?v={item.v}" alt={name} />
			{/if}
		{/key}
		{#if hasPrevious}<button class="nav left" aria-label={t('viewer.previous')} onclick={() => onmove(-1)}><ChevronLeft size={24} /></button>{/if}
		{#if hasNext}<button class="nav right" aria-label={t('viewer.next')} onclick={() => onmove(1)}><ChevronRight size={24} /></button>{/if}
	</div>
	{#if info && item}
		<dl>
			<dt>{t('viewer.date')}</dt>
			<!-- L'heure est celle de l'appareil : aucun changement de fuseau. -->
			<dd>{new Date(item.taken).toLocaleString(i18n.locale, { dateStyle: 'long', timeStyle: 'short', timeZone: 'UTC' })}</dd>
			{#if item.description}<dt>{t('viewer.description')}</dt><dd>{item.description}</dd>{/if}
			<dt>{t('viewer.file')}</dt>
			<dd>{item.path}</dd>
			{#if item.width}<dt>{t('viewer.dimensions')}</dt><dd>{item.width} × {item.height}</dd>{/if}
			{#if item.camera}<dt>{t('viewer.camera')}</dt><dd>{item.camera}</dd>{/if}
			{#if item.lat != null}<dt>{t('viewer.position')}</dt><dd>{item.lat.toFixed(5)}, {item.lon.toFixed(5)}</dd>{/if}
		</dl>
	{/if}
</dialog>

{#if dialog === 'edit' && item}
	<InfoEditor {item} onclose={() => (dialog = null)} ondone={onchange} />
{:else if dialog && item}
	<PhotoActions type={dialog} ids={[item.id]} {space} {spaces} onclose={() => (dialog = null)} ondone={(moved) => moved && onchange(true)} />
{/if}

<style>
	dialog {
		display: flex;
		flex-direction: column;
		width: 100vw;
		height: 100dvh;
		max-width: 100vw;
		max-height: 100dvh;
		margin: 0;
		padding: 0.6rem;
		border: 0;
		background: #0b0d11;
		color: #e6e9f0;
		color-scheme: dark;
	}
	header {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.5rem;
	}
	header span {
		flex: 1;
		min-width: 0;
		overflow: hidden;
		white-space: nowrap;
		text-overflow: ellipsis;
	}
	button,
	.button {
		background: #1a1f29;
		border-color: #2a3140;
		color: #e6e9f0;
	}
	button.danger {
		color: #ff7b7b;
	}
	.stage {
		position: relative;
		flex: 1;
		min-height: 0;
		display: grid;
		grid-template: minmax(0, 1fr) / minmax(0, 1fr);
		place-items: center;
	}
	img,
	video {
		max-width: 100%;
		max-height: 100%;
		min-height: 0;
		object-fit: contain;
	}
	.nav {
		position: absolute;
		top: 45%;
		width: 2.8rem;
		height: 2.8rem;
		padding: 0;
		border-radius: 999px;
		opacity: 0.75;
	}
	.left {
		left: 0;
	}
	.right {
		right: 0;
	}
	dl {
		display: grid;
		grid-template-columns: auto 1fr;
		gap: 0.2rem 1rem;
		margin: 0.6rem 0 0;
		overflow-wrap: anywhere;
	}
	dd {
		margin: 0;
	}
</style>
