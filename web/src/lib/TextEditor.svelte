<script>
	import { t } from './i18n.svelte.js';
	// Éditeur de texte et de code : coloration selon l'extension, enregistrement par Ctrl+S.
	import { onMount, untrack } from 'svelte';
	import { Save } from '@lucide/svelte';
	import { EditorState, Compartment } from '@codemirror/state';
	import { EditorView, keymap, lineNumbers, highlightActiveLine, highlightActiveLineGutter, drawSelection } from '@codemirror/view';
	import { defaultKeymap, history, historyKeymap, indentWithTab } from '@codemirror/commands';
	import { searchKeymap, highlightSelectionMatches } from '@codemirror/search';
	import { LanguageDescription, syntaxHighlighting, defaultHighlightStyle, bracketMatching, indentOnInput } from '@codemirror/language';
	import { languages } from '@codemirror/language-data';
	import { oneDark } from '@codemirror/theme-one-dark';
	import { theme } from './theme.svelte.js';

	let { space, path, name, readOnly = false, text, onchange } = $props();
	let host;
	let view;
	let saved = $state(text);
	let dirty = $state(false);
	let saving = $state(false);
	let error = $state('');
	let language = $state('');
	const themed = new Compartment();
	let support = []; // la langue, une fois chargée
	const dark = $derived(theme.shown !== 'light');

	const light = EditorView.theme({
		'&': { backgroundColor: 'var(--panel)', color: 'var(--text)' },
		'.cm-gutters': { backgroundColor: 'var(--panel)', color: 'var(--muted)', border: 0 },
		'.cm-activeLine, .cm-activeLineGutter': { backgroundColor: 'var(--hover)' }
	});
	const look = (isDark) => (isDark ? oneDark : [light, syntaxHighlighting(defaultHighlightStyle, { fallback: true })]);

	async function save() {
		if (readOnly || saving || !dirty) return;
		const body = view.state.doc.toString();
		saving = true;
		try {
			const res = await fetch(`/api/spaces/${space}/text?path=${encodeURIComponent(path)}`, {
				method: 'PUT',
				headers: { 'X-FlowCloud': '1' },
				body
			});
			if (!res.ok) throw new Error((await res.json().catch(() => ({}))).error || `erreur ${res.status}`);
			saved = body;
			dirty = view.state.doc.toString() !== saved;
			error = '';
		} catch (e) {
			error = e.message;
		}
		saving = false;
	}

	onMount(() => {
		const save_ = { key: 'Mod-s', preventDefault: true, run: () => (save(), true) };
		view = new EditorView({
			parent: host,
			state: EditorState.create({
				doc: text,
				extensions: [
					lineNumbers(),
					highlightActiveLineGutter(),
					highlightActiveLine(),
					history(),
					drawSelection(),
					indentOnInput(),
					bracketMatching(),
					highlightSelectionMatches(),
					EditorView.lineWrapping,
					keymap.of([save_, indentWithTab, ...defaultKeymap, ...historyKeymap, ...searchKeymap]),
					themed.of(look(untrack(() => dark))),
					EditorState.readOnly.of(readOnly),
					EditorView.editable.of(!readOnly),
					EditorView.updateListener.of((u) => {
						if (!u.docChanged) return;
						dirty = u.state.doc.toString() !== saved;
					})
				]
			})
		});
		// La langue se charge à la demande : seul le module utile est téléchargé.
		const lang = LanguageDescription.matchFilename(languages, name);
		if (lang) {
			language = lang.name;
			lang.load().then((s) => ((support = s), view.dispatch({ effects: themed.reconfigure([look(dark), support]) })), () => {});
		}
		return () => view.destroy();
	});

	$effect(() => {
		const isDark = dark;
		untrack(() => view?.dispatch({ effects: themed.reconfigure([look(isDark), support]) }));
	});
	$effect(() => onchange?.(dirty));
</script>

<svelte:window onbeforeunload={(e) => dirty && e.preventDefault()} />

<div class="editor">
	<div class="bar">
		<span class="muted">{language || t('editor.plain')}</span>
		{#if readOnly}<span class="muted">{t('editor.read_only')}</span>{/if}
		{#if error}<span class="error" role="alert">{error}</span>{/if}
		{#if !readOnly}
			<button class="primary" disabled={!dirty || saving} onclick={save}>
				<Save size={17} />{saving ? t('editor.saving') : dirty ? t('editor.save') : t('editor.saved')}
			</button>
		{/if}
	</div>
	<div class="host" bind:this={host}></div>
</div>

<style>
	.editor {
		flex: 1;
		min-height: 0;
		width: 100%;
		display: flex;
		flex-direction: column;
		align-self: stretch;
	}
	.bar {
		display: flex;
		align-items: center;
		justify-content: flex-end;
		gap: 0.8rem;
		padding: 0.35rem 0.8rem;
		background: var(--panel);
		border-bottom: 1px solid var(--line);
	}
	.bar .muted:first-child {
		margin-right: auto;
	}
	.host {
		flex: 1;
		min-height: 0;
		display: flex;
	}
	.host :global(.cm-editor) {
		flex: 1;
		min-width: 0;
		height: 100%;
	}
	.host :global(.cm-scroller) {
		font-family: ui-monospace, 'SFMono-Regular', Menlo, Consolas, monospace;
		font-size: 0.92rem;
	}
</style>
