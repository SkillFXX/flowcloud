<script>
	import { onMount } from 'svelte';
	import { page } from '$app/state';
	import { api } from '#lib/api.js';

	let error = $state('');

	const loadScript = (src) =>
		new Promise((ok, ko) => {
			const el = document.createElement('script');
			el.src = src;
			el.onload = ok;
			el.onerror = () => ko(new Error('OnlyOffice est injoignable.'));
			document.head.append(el);
		});

	onMount(() => {
		let editor;
		const q = page.url.searchParams;
		(async () => {
			const space = encodeURIComponent(q.get('space'));
			const { server, config } = await api('GET', `/spaces/${space}/editor?path=${encodeURIComponent(q.get('path') ?? '')}`);
			document.title = config.document.title;
			await loadScript(`${server}/web-apps/apps/api/documents/api.js`);
			editor = new window.DocsAPI.DocEditor('editor', {
				...config,
				width: '100%',
				height: '100%',
				type: matchMedia('(max-width: 45rem)').matches ? 'mobile' : 'desktop'
			});
		})().catch((e) => (error = e.message));
		return () => editor?.destroyEditor();
	});
</script>

<div class="frame">
	{#if error}<p class="error" role="alert">{error}</p>{/if}
	<div id="editor"></div>
</div>

<style>
	.frame {
		height: 100dvh;
	}
	p {
		padding: 1rem;
		margin: 0;
	}
</style>
