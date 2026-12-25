<script>
	import { t } from '#lib/i18n.svelte.js';
	// Un fichier ouvert dans l'application : éditeur OnlyOffice ou aperçu, avec retour en haut à gauche.
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { ArrowLeft, Download } from '@lucide/svelte';
	import { api, contentUrl, markOpened } from '#lib/api.js';
	import FileIcon from '#lib/FileIcon.svelte';
	import TextEditor from '#lib/TextEditor.svelte';
	import Drawing from '#lib/Drawing.svelte';

	const q = page.url.searchParams;
	const space = q.get('space');
	const path = q.get('path') ?? '';
	const name = q.get('name') || path.split('/').pop();

	const find = q.get('find');
	let anchor = $state(q.get('page') ? `#page=${parseInt(q.get('page'), 10)}` : ''); // page d'un PDF

	const office = /\.(docx?|xlsx?|pptx?|odt|ods|odp|rtf|csv)$/i.test(name);
	const image = /\.(jpe?g|png|gif|webp|avif|bmp)$/i.test(name);
	const video = /\.(mp4|webm|m4v|mov)$/i.test(name);
	const audio = /\.(mp3|ogg|wav|m4a|flac)$/i.test(name);
	const framed = /\.pdf$/i.test(name);
	const drawing = /\.excalidraw$/i.test(name);
	const MAX_TEXT = 2 * 1024 * 1024;

	// Les autres fichiers sont essayés comme du texte : un contenu binaire ou trop gros n'a pas d'aperçu.
	let kind = $state(office ? 'office' : image ? 'image' : video ? 'video' : audio ? 'audio' : framed ? (find ? 'wait' : 'frame') : drawing ? 'wait' : 'probe');
	let text = $state('');
	let readOnly = $state(true);
	let dirty = $state(false);

	async function probe(draw = false) {
		try {
			const res = await fetch(contentUrl(space, path), { headers: { 'X-FlowCloud': '1' } });
			if (!res.ok) throw new Error(`erreur ${res.status}`);
			if (Number(res.headers.get('Content-Length')) > MAX_TEXT) return (kind = 'big');
			const bytes = new Uint8Array(await res.arrayBuffer());
			if (bytes.length > MAX_TEXT) return (kind = 'big');
			if (bytes.subarray(0, 8192).includes(0)) {
				// Un document bureautique renommé : on reconnaît son contenu et on propose le bon nom.
				const head = new TextDecoder('latin1').decode(bytes.subarray(0, 4096));
				if (head.startsWith('PK\x03\x04')) actual = head.includes('word/') ? 'docx' : head.includes('xl/') ? 'xlsx' : head.includes('ppt/') ? 'pptx' : '';
				return (kind = 'binary');
			}
			text = new TextDecoder('utf-8', { fatal: true }).decode(bytes);
			const details = await api('GET', `/spaces/${encodeURIComponent(space)}/details?path=${encodeURIComponent(path)}`);
			readOnly = details.role === 'viewer';
			kind = draw ? 'draw' : 'text';
		} catch (e) {
			// Un contenu qui n'est pas de l'UTF-8 valide lève une TypeError : ce n'est pas du texte.
			kind = 'none';
			if (!(e instanceof TypeError)) error = e.message;
		}
	}
	let error = $state('');
	let actual = $state(''); // vrai format d'un document renommé

	async function renameToActual() {
		const to = path.replace(/\.[^./]*$/, '') + '.' + actual;
		try {
			await api('POST', `/spaces/${encodeURIComponent(space)}/move`, { from: path, to });
			const next = new URLSearchParams({ space, path: to, name: to.split('/').pop() });
			location.replace(`/edit?${next}`);
		} catch (e) {
			error = e.message;
		}
	}

	// Retour à la vue d'où l'on vient ; à défaut (lien direct), à l'accueil.
	let came = false;
	const back = () => {
		if (dirty && !confirm(t('editor.unsaved'))) return;
		if (came) history.back();
		else goto('/');
	};

	const loadScript = (src) =>
		new Promise((ok, ko) => {
			if (window.DocsAPI) return ok();
			const el = document.createElement('script');
			el.src = src;
			el.onload = ok;
			el.onerror = () => (el.remove(), ko(new Error(t('editor.office_unreachable'))));
			document.head.append(el);
		});

	onMount(() => {
		came = history.length > 1;
		document.title = name;
		markOpened(space, path);
		let editor;
		let left = false;
		if (kind === 'probe') probe();
		if (framed && find)
			api('GET', `/spaces/${encodeURIComponent(space)}/page?${new URLSearchParams({ path, q: find })}`)
				.then((found) => found.page && (anchor = `#page=${found.page}&search=${encodeURIComponent(find)}`), () => {})
				.then(() => (kind = 'frame'));
		// Un dessin s'ouvre dans Excalidraw si le module est actif, sinon comme du texte.
		if (drawing) api('GET', '/status').then((st) => probe(st.draw));
		if (office) {
			(async () => {
				const status = await api('GET', '/status');
				if (!status.office) return (kind = 'none');
				const { server, config } = await api('GET', `/spaces/${encodeURIComponent(space)}/editor?path=${encodeURIComponent(path)}`);
				await loadScript(`${server}/web-apps/apps/api/documents/api.js`);
				if (left) return;
				editor = new window.DocsAPI.DocEditor('editor', {
					...config,
					width: '100%',
					height: '100%',
					type: matchMedia('(max-width: 45rem)').matches ? 'mobile' : 'desktop'
				});
			})().catch((e) => (error = e.message));
		}
		return () => {
			left = true;
			editor?.destroyEditor();
			document.title = 'FlowCloud';
		};
	});
</script>

<div class="page">
	<header>
		<button class="icon" aria-label={t('common.back')} title={t('common.back')} onclick={back}><ArrowLeft size={22} /></button>
		<FileIcon {name} />
		<strong>{name}</strong>
		<a class="button icon" aria-label={t('common.download')} title={t('common.download')} href={contentUrl(space, path, true)}><Download size={20} /></a>
	</header>
	<div class="body">
		{#if error}<p class="error" role="alert">{error}</p>{/if}
		{#if kind === 'office'}
			<div class="frame"><div id="editor"></div></div>
		{:else if kind === 'image'}
			<img src={contentUrl(space, path)} alt={name} />
		{:else if kind === 'video'}
			<!-- svelte-ignore a11y_media_has_caption -->
			<video src={contentUrl(space, path)} controls autoplay></video>
		{:else if kind === 'audio'}
			<audio src={contentUrl(space, path)} controls autoplay></audio>
		{:else if kind === 'probe' || kind === 'wait'}
			<p class="muted">{t('common.loading')}</p>
		{:else if kind === 'text'}
			<TextEditor {space} {path} {name} {readOnly} {text} onchange={(d) => (dirty = d)} />
		{:else if kind === 'draw'}
			<Drawing {space} {path} {readOnly} {text} onchange={(d) => (dirty = d)} />
		{:else if kind === 'frame'}
			<iframe src={contentUrl(space, path) + anchor} title={name}></iframe>
		{:else}
			<div class="none">
				<FileIcon {name} size={56} />
				<p class="muted">{kind === 'big' ? t('editor.too_big') : kind === 'binary' ? (actual ? t('editor.renamed_office', { ext: actual }) : t('editor.binary')) : t('editor.no_preview')}</p>
				{#if actual}<button class="primary" onclick={renameToActual}>{t('editor.rename_to', { ext: actual })}</button>{/if}
				<a class={{ button: true, primary: !actual }} href={contentUrl(space, path, true)}>{t('common.download')}</a>
			</div>
		{/if}
	</div>
</div>

<style>
	.page {
		display: flex;
		flex-direction: column;
		height: 100dvh;
	}
	header {
		display: flex;
		align-items: center;
		gap: 0.7rem;
		padding: 0.45rem 0.8rem;
		background: var(--panel);
		border-bottom: 1px solid var(--line);
	}
	strong {
		flex: 1;
		min-width: 0;
		overflow: hidden;
		white-space: nowrap;
		text-overflow: ellipsis;
		font-weight: 500;
	}
	.body {
		flex: 1;
		min-height: 0;
		display: flex;
		flex-direction: column;
		align-items: center;
		justify-content: center;
	}
	.frame,
	iframe {
		width: 100%;
		height: 100%;
		border: 0;
	}
	iframe {
		background: white;
	}
	img,
	video {
		max-width: 100%;
		max-height: 100%;
		object-fit: contain;
	}
	.none {
		display: flex;
		flex-direction: column;
		align-items: center;
	}
</style>
