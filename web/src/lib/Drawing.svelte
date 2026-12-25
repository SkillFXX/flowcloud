<script>
	import { t, i18n } from './i18n.svelte.js';
	// Dessin Excalidraw : le fichier .excalidraw est du JSON, enregistré tout seul peu après chaque modification.
	import { onMount } from 'svelte';
	import { theme } from './theme.svelte.js';

	let { space, path, readOnly = false, text, onchange } = $props();
	let host;
	let board;
	let state_ = $state(''); // '', 'saving', 'saved'
	let error = $state('');
	let loadError = $state('');
	let saved = null; // dernier contenu connu du fichier
	let latest = null; // fonction qui sérialise l'état courant
	let timer;
	let saving = false;
	let leader = true; // à plusieurs, un seul participant enregistre
	let since = 0; // première modification pas encore enregistrée
	const dark = $derived(theme.shown !== 'light');

	async function save() {
		clearTimeout(timer);
		if (readOnly || !latest || !leader) return;
		if (saving) return (timer = setTimeout(save, 500));
		const body = latest();
		since = 0;
		if (body === saved) return onchange(false);
		saving = true;
		state_ = 'saving';
		try {
			const res = await fetch(`/api/spaces/${space}/text?path=${encodeURIComponent(path)}`, { method: 'PUT', headers: { 'X-FlowCloud': '1' }, body });
			if (!res.ok) throw new Error((await res.json().catch(() => ({}))).error || `erreur ${res.status}`);
			saved = body;
			error = '';
			state_ = 'saved';
			onchange(latest() !== saved);
		} catch (e) {
			error = e.message;
			state_ = '';
		}
		saving = false;
	}

	onMount(() => {
		let gone = false;
		const hide = () => document.visibilityState === 'hidden' && save();
		document.addEventListener('visibilitychange', hide);
		import('./excalidraw.js')
			.then(({ mount }) => {
				if (gone) return;
				board = mount(host, {
					space,
					path,
					data: text,
					dark,
					lang: i18n.locale,
					readOnly,
					onchange: (serialize) => {
						latest = serialize;
						// Le premier appel décrit le fichier tel qu'il a été ouvert : rien à enregistrer.
						if (saved === null) return (saved = serialize());
						if (readOnly) return;
						if (!leader) return;
						onchange(true);
						clearTimeout(timer);
						// Peu après le dernier geste, mais sans attendre indéfiniment une pause.
						since ||= Date.now();
						timer = setTimeout(save, Date.now() - since > 8000 ? 0 : 1200);
					},
					onleader: (is) => {
						if (leader === is) return;
						leader = is;
						if (is) return save(); // le précédent est parti : enregistrer ce qu'il n'a peut-être pas pu
						clearTimeout(timer);
						state_ = '';
						onchange(false);
					}
				});
			})
			.catch((e) => (loadError = e instanceof SyntaxError ? t('editor.draw_invalid') : e.message));
		return () => {
			gone = true;
			document.removeEventListener('visibilitychange', hide);
			save();
			board?.destroy();
		};
	});
	$effect(() => board?.theme(dark));
</script>

<div class="draw">
	{#if loadError}<p class="error" role="alert">{loadError}</p>{/if}
	<div class="board" bind:this={host}></div>
	{#if error}
		<p class="status error" role="alert">{error}</p>
	{:else if state_}
		<p class="status muted">{state_ === 'saving' ? t('editor.saving') : t('editor.saved')}</p>
	{/if}
</div>

<style>
	.draw {
		position: relative;
		align-self: stretch;
		width: 100%;
		flex: 1;
		min-height: 0;
		display: flex;
	}
	.board {
		flex: 1;
		min-width: 0;
	}
	.status {
		position: absolute;
		left: 50%;
		bottom: 0.6rem;
		transform: translateX(-50%);
		margin: 0;
		padding: 0.2rem 0.7rem;
		border-radius: 999px;
		background: var(--panel);
		border: 1px solid var(--line);
		font-size: 0.85rem;
		z-index: 10;
		pointer-events: none;
	}
</style>
