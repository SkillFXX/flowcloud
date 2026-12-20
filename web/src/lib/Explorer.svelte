<script>
	import { api, join, upload, contentUrl, openFile, fileUrl, features, formatSize, formatDate } from './api.js';
	import Modal from './Modal.svelte';
	import SharePanel from './SharePanel.svelte';

	let { space, path, navigate } = $props();
	let entries = $state([]);
	let selected = $state([]);
	let error = $state('');
	let loading = $state(true);
	let dialog = $state(null); // { type, ... }
	let transfers = $state([]);
	let dragging = $state(false);
	const canWrite = $derived(space.role !== 'viewer');
	// Un élément reçu en partage ne peut pas être repartagé.
	const canShare = $derived(canWrite && !space.shared);
	const crumbs = $derived(path ? path.split('/') : []);

	async function refresh() {
		const [s, p] = [space.id, path];
		try {
			const list = await api('GET', `/spaces/${s}/files?path=${encodeURIComponent(p)}`);
			if (s !== space.id || p !== path) return; // réponse périmée
			entries = list;
			error = '';
		} catch (e) {
			entries = [];
			error = e.message;
		}
		loading = false;
	}

	$effect(() => {
		space.id;
		path;
		selected = [];
		loading = true;
		refresh();
	});

	async function run(action) {
		try {
			await action();
			error = '';
			dialog = null;
		} catch (e) {
			if (dialog) dialog.error = e.message;
			else error = e.message;
		}
		selected = [];
		await refresh();
	}

	function open(entry) {
		const target = join(path, entry.name);
		if (entry.dir) navigate({ path: target });
		else openFile(space.id, target);
	}

	function submitName(event) {
		event.preventDefault();
		const name = dialog.name.trim();
		if (!name || name.includes('/')) return (dialog.error = 'Nom invalide');
		if (dialog.type === 'folder') {
			run(() => api('POST', `/spaces/${space.id}/folders`, { path: join(path, name) }));
		} else {
			const from = join(path, dialog.from);
			run(() => api('POST', `/spaces/${space.id}/move`, { from, to: join(path, name) }));
		}
	}

	async function createDocument(event) {
		event.preventDefault();
		const name = dialog.name.trim();
		if (!name || name.includes('/')) return (dialog.error = 'Nom invalide');
		const file = `${name}.${dialog.ext}`;
		const [spaceId, dir] = [space.id, path];
		// L'onglet s'ouvre tout de suite, sinon le navigateur le bloque après l'attente.
		const tab = features.office ? window.open('', '_blank') : null;
		await run(async () => {
			try {
				const created = await api('POST', `/spaces/${spaceId}/documents`, { path: join(dir, file) });
				if (tab) tab.location = fileUrl(spaceId, join(dir, created.name));
			} catch (e) {
				tab?.close();
				throw e;
			}
		});
	}

	async function browse(dir) {
		const list = await api('GET', `/spaces/${space.id}/files?path=${encodeURIComponent(dir)}`);
		const moving = dialog.names.map((n) => join(path, n));
		dialog.dir = dir;
		dialog.folders = list.filter((e) => e.dir && !moving.includes(join(dir, e.name)));
	}

	function startMove(names) {
		dialog = { type: 'move', names, dir: '', folders: [] };
		browse('');
	}

	const move = () =>
		run(async () => {
			for (const n of dialog.names)
				await api('POST', `/spaces/${space.id}/move`, { from: join(path, n), to: join(dialog.dir, n) });
		});

	const remove = (names) =>
		run(async () => {
			for (const n of names)
				await api('DELETE', `/spaces/${space.id}/files?path=${encodeURIComponent(join(path, n))}`);
		});

	// items : { file, dir } où dir est le dossier relatif au dossier courant
	async function send(items) {
		if (!canWrite) return;
		const [spaceId, base] = [space.id, path];
		for (const { file, dir } of items) {
			transfers.push({ name: file.name, size: file.size, sent: 0, error: '', done: false });
			const t = transfers.at(-1);
			try {
				await upload(spaceId, dir ? join(base, dir) : base, file, (n) => (t.sent = n));
				t.done = true;
			} catch (e) {
				t.error = e.message;
			}
			await refresh();
		}
	}

	function picked(event) {
		send([...event.target.files].map((file) => ({ file, dir: '' })));
		event.target.value = '';
	}

	// Parcourt un dossier glissé-déposé.
	async function walk(entry, dir, out) {
		if (entry.isFile) {
			out.push({ file: await new Promise((ok, ko) => entry.file(ok, ko)), dir });
			return;
		}
		const reader = entry.createReader();
		for (;;) {
			const batch = await new Promise((ok, ko) => reader.readEntries(ok, ko));
			if (!batch.length) break;
			for (const child of batch) await walk(child, join(dir, entry.name), out);
		}
	}

	async function drop(event) {
		event.preventDefault();
		dragging = false;
		const roots = [...event.dataTransfer.items].map((i) => i.webkitGetAsEntry()).filter(Boolean);
		const out = [];
		for (const r of roots) await walk(r, '', out);
		send(out);
	}

	const hasFiles = (e) => canWrite && e.dataTransfer.types.includes('Files');
</script>

<svelte:window onbeforeunload={(e) => transfers.some((t) => !t.done && !t.error) && e.preventDefault()} />

<section
	class={{ dragging }}
	aria-label="Contenu du dossier"
	ondragover={(e) => hasFiles(e) && (e.preventDefault(), (dragging = true))}
	ondragleave={(e) => !e.currentTarget.contains(e.relatedTarget) && (dragging = false)}
	ondrop={(e) => hasFiles(e) && drop(e)}
>
	<nav aria-label="Fil d'Ariane">
		<button class="link" onclick={() => navigate({ path: '' })}>{space.name}</button>
		{#each crumbs as crumb, i}
			<span class="muted">/</span>
			<button class="link" onclick={() => navigate({ path: crumbs.slice(0, i + 1).join('/') })}>{crumb}</button>
		{/each}
	</nav>

	<div class="toolbar">
		{#if canWrite}
			<label class="button primary">Envoyer des fichiers<input type="file" multiple hidden onchange={picked} /></label>
			<button onclick={() => (dialog = { type: 'folder', name: '' })}>Nouveau dossier</button>
			<button onclick={() => (dialog = { type: 'document', name: '', ext: 'docx' })}>Nouveau document</button>
		{/if}
		{#if entries.length}
			<a class="button" href={contentUrl(space.id, path, true)}>Télécharger en ZIP</a>
		{/if}
		{#if selected.length && canWrite}
			<button onclick={() => startMove([...selected])}>Déplacer ({selected.length})</button>
			<button class="danger" onclick={() => remove([...selected])}>Mettre à la corbeille</button>
		{/if}
	</div>

	{#if error}<p class="error" role="alert">{error}</p>{/if}

	<ul>
		{#each entries as entry (entry.name)}
			<li>
				{#if canWrite}<input type="checkbox" aria-label="Sélectionner {entry.name}" value={entry.name} bind:group={selected} />{/if}
				<button class="name" onclick={() => open(entry)}>
					<span aria-hidden="true">{entry.dir ? '📁' : '📄'}</span>
					<span class="text">{entry.name}</span>
				</button>
				{#if entry.shared}
					<button class="link" title="Voir les partages" aria-label="Partages de {entry.name}" onclick={() => (dialog = { type: 'share', entry })}>🔗</button>
				{/if}
				<span class="meta muted">{entry.dir ? '' : formatSize(entry.size)}</span>
				<span class="meta muted date">{formatDate(entry.modified)}</span>
				<button class="link" aria-label="Actions sur {entry.name}" onclick={() => (dialog = { type: 'actions', entry })}>⋯</button>
			</li>
		{:else}
			{#if !loading && !error}<li class="empty muted">Ce dossier est vide.</li>{/if}
		{/each}
	</ul>
</section>

{#if transfers.length}
	<aside aria-label="Envois">
		<header>
			<strong>Envois {transfers.filter((t) => t.done).length}/{transfers.length}</strong>
			{#if transfers.every((t) => t.done || t.error)}<button class="link" onclick={() => (transfers = [])}>✕</button>{/if}
		</header>
		{#each transfers as t}
			<div>
				<span class="text">{t.name}</span>
				{#if t.error}<span class="error">{t.error}</span>
				{:else}<progress max={t.size || 1} value={t.done ? t.size || 1 : t.sent}></progress>{/if}
			</div>
		{/each}
	</aside>
{/if}

{#if dialog?.type === 'folder' || dialog?.type === 'rename'}
	<Modal title={dialog.type === 'folder' ? 'Nouveau dossier' : 'Renommer'} onclose={() => (dialog = null)}>
		<form onsubmit={submitName}>
			<!-- svelte-ignore a11y_autofocus -->
			<input type="text" aria-label="Nom" required autofocus bind:value={dialog.name} />
			<button class="primary">Valider</button>
		</form>
		{#if dialog.error}<p class="error">{dialog.error}</p>{/if}
	</Modal>
{:else if dialog?.type === 'document'}
	<Modal title="Nouveau document" onclose={() => (dialog = null)}>
		<form onsubmit={createDocument}>
			<!-- svelte-ignore a11y_autofocus -->
			<input type="text" aria-label="Nom" placeholder="Nom" required autofocus bind:value={dialog.name} />
			<select aria-label="Type" bind:value={dialog.ext}>
				<option value="docx">Texte (.docx)</option>
				<option value="xlsx">Tableur (.xlsx)</option>
				<option value="pptx">Présentation (.pptx)</option>
			</select>
			<button class="primary">Créer</button>
		</form>
		{#if dialog.error}<p class="error">{dialog.error}</p>{/if}
	</Modal>
{:else if dialog?.type === 'actions'}
	{const entry = $derived(dialog.entry)}
	<Modal title={entry.name} onclose={() => (dialog = null)}>
		<div class="stack">
			<a class="button" href={contentUrl(space.id, join(path, entry.name), true)}>{entry.dir ? 'Télécharger en ZIP' : 'Télécharger'}</a>
			{#if canShare}
				<button onclick={() => (dialog = { type: 'share', entry })}>Partager</button>
			{/if}
			{#if canWrite}
				<button onclick={() => (dialog = { type: 'rename', from: entry.name, name: entry.name })}>Renommer</button>
				<button onclick={() => startMove([entry.name])}>Déplacer</button>
				<button class="danger" onclick={() => remove([entry.name])}>Mettre à la corbeille</button>
			{/if}
		</div>
	</Modal>
{:else if dialog?.type === 'share'}
	<Modal title={`Partages de « ${dialog.entry.name} »`} onclose={() => (dialog = null)}>
		<SharePanel {space} path={join(path, dialog.entry.name)} onchange={refresh} />
	</Modal>
{:else if dialog?.type === 'move'}
	<Modal title="Déplacer vers…" onclose={() => (dialog = null)}>
		<div class="stack">
			<p class="muted">{space.name}{dialog.dir ? ' / ' + dialog.dir : ''}</p>
			{#if dialog.dir}<button onclick={() => browse(dialog.dir.split('/').slice(0, -1).join('/'))}>↑ Dossier parent</button>{/if}
			{#each dialog.folders as f}<button onclick={() => browse(join(dialog.dir, f.name))}>📁 {f.name}</button>{/each}
			<button class="primary" disabled={dialog.dir === path} onclick={move}>Déplacer ici</button>
			{#if dialog.error}<p class="error">{dialog.error}</p>{/if}
		</div>
	</Modal>
{/if}

<style>
	section {
		min-height: 70dvh;
		border: 2px dashed transparent;
		border-radius: 14px;
	}
	section.dragging {
		border-color: var(--accent);
		background: var(--accent-soft);
	}
	nav {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		font-size: 1.15rem;
		font-weight: 600;
		overflow-wrap: anywhere;
	}
	.toolbar {
		display: flex;
		flex-wrap: wrap;
		gap: 0.5rem;
		margin: 1rem 0;
	}
	ul {
		list-style: none;
		margin: 0;
		padding: 0;
		background: var(--panel);
		border: 1px solid var(--line);
		border-radius: 12px;
	}
	li {
		display: flex;
		align-items: center;
		gap: 0.7rem;
		padding: 0.3rem 0.8rem;
		border-bottom: 1px solid var(--line);
	}
	li:last-child {
		border-bottom: 0;
	}
	.name {
		flex: 1;
		min-width: 0;
		display: flex;
		gap: 0.6rem;
		border: 0;
		background: none;
		text-align: left;
		padding: 0.45rem 0;
	}
	.text {
		overflow: hidden;
		white-space: nowrap;
		text-overflow: ellipsis;
	}
	.meta {
		width: 6rem;
		text-align: right;
		white-space: nowrap;
		font-size: 0.85rem;
	}
	.empty {
		justify-content: center;
		padding: 2.5rem;
	}
	.stack {
		display: flex;
		flex-direction: column;
		gap: 0.5rem;
		max-height: 60dvh;
		overflow: auto;
	}
	.stack p {
		margin: 0;
	}
	form {
		display: flex;
		flex-wrap: wrap;
		gap: 0.5rem;
	}
	form input {
		flex: 1;
		min-width: 0;
	}
	aside {
		position: fixed;
		right: 1rem;
		bottom: 1rem;
		width: min(22rem, calc(100vw - 2rem));
		max-height: 40dvh;
		overflow: auto;
		background: var(--panel);
		border: 1px solid var(--line);
		border-radius: 12px;
		padding: 0.8rem;
		box-shadow: 0 8px 30px rgb(0 0 0 / 0.18);
	}
	aside header,
	aside div {
		display: flex;
		justify-content: space-between;
		align-items: center;
		gap: 0.8rem;
		padding: 0.2rem 0;
	}
	progress {
		width: 7rem;
		flex: none;
	}
	@media (max-width: 40rem) {
		.date {
			display: none;
		}
		.meta {
			width: auto;
		}
	}
</style>
