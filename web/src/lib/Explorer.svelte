<script>
	import {
		ChevronRight, Download, EllipsisVertical, FilePlus2, FileSpreadsheet, FileText, FolderInput, FolderPlus, FolderUp,
		House, LayoutGrid, List, Pencil, Presentation, RefreshCw, Share2, Trash2, Upload, ArrowDownUp, ExternalLink, Check, X, Info, Pin, PinOff
	} from '@lucide/svelte';
	import { api, join, upload, contentUrl, thumbUrl, openFile, formatSize, formatDate } from './api.js';
	import { shell, findPin, loadPins, togglePin } from './shell.svelte.js';
	import Modal from './Modal.svelte';
	import Menu from './Menu.svelte';
	import FileIcon from './FileIcon.svelte';
	import SharePanel from './SharePanel.svelte';
	import Details from './Details.svelte';

	let { space, path, me, navigate } = $props();
	let entries = $state([]);
	let selected = $state([]);
	let error = $state('');
	let loading = $state(true);
	let dialog = $state(null); // { type, ... }
	let menu = $state(null); // { x, y, items }
	let transfers = $state([]);
	let dragging = $state(false); // fichiers venus de l'ordinateur
	let moving = $state([]); // noms déplacés à la souris
	let over = $state(null); // dossier survolé
	let view = $state(localStorage.getItem('view') || 'grid');
	let sort = $state(localStorage.getItem('sort') || 'name');
	let filePicker, dirPicker;
	let details = $state(null); // nom de l'élément dont le panneau est ouvert
	let version = $state(0); // le panneau se recharge quand le dossier change

	const canWrite = $derived(space.role !== 'viewer');
	// Un élément reçu en partage ne peut pas être repartagé.
	const canShare = $derived(canWrite && !space.shared);
	const crumbs = $derived(path ? path.split('/') : []);
	const previewable = /\.(jpe?g|png|gif|webp|avif|heic|heif|tiff?|pdf|mp4|mov|m4v|webm|avi|mkv)$/i;

	const byName = (a, b) => a.name.localeCompare(b.name, 'fr', { numeric: true });
	const sorts = {
		name: ['Nom', byName],
		date: ['Date de modification', (a, b) => new Date(b.modified) - new Date(a.modified) || byName(a, b)],
		size: ['Taille', (a, b) => b.size - a.size || byName(a, b)]
	};
	const sorted = $derived([...entries].sort(sorts[sort]?.[1] ?? byName));
	const folders = $derived(sorted.filter((e) => e.dir));
	const files = $derived(sorted.filter((e) => !e.dir));

	async function refresh() {
		const [s, p] = [space.id, path];
		try {
			const list = await api('GET', `/spaces/${s}/files?path=${encodeURIComponent(p)}`);
			if (s !== space.id || p !== path) return; // réponse périmée
			entries = list;
			version++;
			loadPins().catch(() => {}); // un dossier déplacé ou supprimé peut être épinglé
			if (details && !list.some((e) => e.name === details)) details = null;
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
		moving = [];
		details = null;
		loading = true;
		refresh();
	});

	const newItems = () => [
		{ label: 'Envoyer des fichiers', icon: Upload, run: () => filePicker.click() },
		{ label: 'Envoyer un dossier', icon: FolderUp, run: () => dirPicker.click() },
		{ label: 'Nouveau dossier', icon: FolderPlus, run: () => (dialog = { type: 'folder', name: '' }) },
		{ label: 'Document texte', icon: FileText, run: () => newDocument('docx') },
		{ label: 'Tableur', icon: FileSpreadsheet, run: () => newDocument('xlsx') },
		{ label: 'Présentation', icon: Presentation, run: () => newDocument('pptx') }
	];
	const newDocument = (ext) => (dialog = { type: 'document', name: '', ext });

	$effect(() => {
		shell.actions = canWrite ? newItems() : [];
		return () => (shell.actions = []);
	});

	const zipUrl = (names) =>
		`/api/spaces/${space.id}/zip?${new URLSearchParams([['path', path], ...names.map((n) => ['name', n])])}`;

	// Un seul fichier se télécharge tel quel ; un dossier ou plusieurs éléments en ZIP.
	function downloadUrl(names) {
		if (names.length > 1) return zipUrl(names);
		return contentUrl(space.id, join(path, names[0]), true);
	}

	// Barre de sélection, affichée dans l'en-tête de la page.
	$effect(() => {
		const names = [...selected];
		const one = names.length === 1 && entries.find((e) => e.name === names[0]);
		shell.selection = names.length
			? {
					count: names.length,
					clear: () => (selected = []),
					actions: [
						one && { label: 'Ouvrir', icon: ExternalLink, run: () => open(one) },
						{ label: 'Télécharger', icon: Download, href: downloadUrl(names) },
						one && canShare && { label: 'Partager', icon: Share2, run: () => (dialog = { type: 'share', entry: one }) },
						one && canWrite && { label: 'Renommer', icon: Pencil, run: () => (dialog = { type: 'rename', from: one.name, name: one.name }) },
						one && { label: 'Détails', icon: Info, run: () => (details = one.name) },
						canWrite && { label: 'Déplacer', icon: FolderInput, run: () => startMove(names) },
						canWrite && { label: 'Mettre à la corbeille', icon: Trash2, danger: true, run: () => remove(names) }
					].filter(Boolean)
				}
			: null;
		return () => (shell.selection = null);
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
		else openFile(space.id, target, entry.name);
	}

	function toggle(name) {
		selected = selected.includes(name) ? selected.filter((n) => n !== name) : [...selected, name];
		// Panneau ouvert : il suit l'élément sélectionné.
		if (details && selected.length === 1) details = selected[0];
	}

	// Clic simple : ouvrir. Ctrl ou Maj, ou sélection en cours : ajouter à la sélection.
	function clicked(event, entry) {
		if (event.ctrlKey || event.metaKey || event.shiftKey || selected.length) toggle(entry.name);
		else open(entry);
	}

	function showMenu(event, items) {
		event.preventDefault();
		event.stopPropagation();
		const box = event.currentTarget.getBoundingClientRect();
		const keyboard = !event.clientX && !event.clientY;
		menu = { x: keyboard ? box.left : event.clientX, y: keyboard ? box.bottom : event.clientY, items };
	}

	function entryMenu(event, entry) {
		const names = selected.includes(entry.name) ? [...selected] : [entry.name];
		const one = names.length === 1;
		showMenu(event, [
			one && { label: 'Ouvrir', icon: ExternalLink, run: () => open(entry) },
			{
				label: entry.dir || !one ? 'Télécharger en ZIP' : 'Télécharger',
				icon: Download,
				href: downloadUrl(names)
			},
			one && { label: 'Voir les détails', icon: Info, run: () => (details = entry.name) },
			one && entry.dir && pinItem(join(path, entry.name)),
			one && canShare && { label: 'Partager', icon: Share2, run: () => (dialog = { type: 'share', entry }) },
			one && canWrite && { label: 'Renommer', icon: Pencil, run: () => (dialog = { type: 'rename', from: entry.name, name: entry.name }) },
			{ label: selected.includes(entry.name) ? 'Désélectionner' : 'Sélectionner', icon: Check, run: () => toggle(entry.name) },
			canWrite && { label: 'Déplacer', icon: FolderInput, run: () => startMove(names) },
			canWrite && { label: 'Mettre à la corbeille', icon: Trash2, danger: true, run: () => remove(names) }
		]);
	}

	function pinItem(target) {
		const pinned = !!findPin(space.id, target);
		return {
			label: pinned ? 'Retirer des épinglés' : 'Épingler à gauche',
			icon: pinned ? PinOff : Pin,
			run: () => togglePin(space.id, target).catch((e) => (error = e.message))
		};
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
		const [spaceId, dir, ext] = [space.id, path, dialog.ext];
		let created;
		await run(async () => (created = await api('POST', `/spaces/${spaceId}/documents`, { path: join(dir, `${name}.${ext}`) })));
		if (created) openFile(spaceId, join(dir, created.name), created.name);
	}

	async function browse(dir) {
		const list = await api('GET', `/spaces/${space.id}/files?path=${encodeURIComponent(dir)}`);
		const excluded = dialog.names.map((n) => join(path, n));
		dialog.dir = dir;
		dialog.folders = list.filter((e) => e.dir && !excluded.includes(join(dir, e.name)));
	}

	function startMove(names) {
		dialog = { type: 'move', names, dir: '', folders: [] };
		browse('');
	}

	const moveTo = (names, dir) =>
		run(async () => {
			for (const n of names) await api('POST', `/spaces/${space.id}/move`, { from: join(path, n), to: join(dir, n) });
		});

	const remove = (names) =>
		run(async () => {
			for (const n of names) await api('DELETE', `/spaces/${space.id}/files?path=${encodeURIComponent(join(path, n))}`);
		});

	// items : { file, dir } où dir est le dossier relatif à target
	async function send(items, target = path) {
		if (!canWrite) return;
		const spaceId = space.id;
		for (const { file, dir } of items) {
			transfers.push({ name: file.name, size: file.size, sent: 0, error: '', done: false });
			const t = transfers.at(-1);
			try {
				await upload(spaceId, dir ? join(target, dir) : target, file, (n) => (t.sent = n));
				t.done = true;
			} catch (e) {
				t.error = e.message;
			}
			await refresh();
		}
	}

	function picked(event) {
		send(
			[...event.target.files].map((file) => ({
				file,
				dir: file.webkitRelativePath.split('/').slice(0, -1).join('/')
			}))
		);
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

	async function receive(event, target) {
		const roots = [...event.dataTransfer.items].map((i) => i.webkitGetAsEntry()).filter(Boolean);
		const out = [];
		for (const r of roots) await walk(r, '', out);
		send(out, target);
	}

	const hasFiles = (e) => canWrite && !moving.length && e.dataTransfer.types.includes('Files');

	function dragStart(event, entry) {
		moving = selected.includes(entry.name) ? [...selected] : [entry.name];
		event.dataTransfer.effectAllowed = 'move';
		event.dataTransfer.setData('text/plain', moving.join('\n'));
	}

	const dragEnd = () => {
		moving = [];
		over = null;
	};

	// Cible de dépôt : un dossier affiché ou un élément du fil d'Ariane (dir = chemin dans l'espace).
	const accepts = (event, dir) =>
		moving.length ? dir !== path && !moving.some((n) => join(path, n) === dir) : hasFiles(event);

	function dragOver(event, dir) {
		if (!accepts(event, dir)) return;
		event.preventDefault();
		event.stopPropagation();
		over = dir;
		dragging = false;
	}

	function dropOn(event, dir) {
		if (!accepts(event, dir)) return;
		event.preventDefault();
		event.stopPropagation();
		over = null;
		if (!moving.length) return receive(event, dir);
		const names = moving;
		moving = [];
		moveTo(names, dir);
	}

	function dropHere(event) {
		if (!hasFiles(event)) return;
		event.preventDefault();
		dragging = false;
		receive(event, path);
	}
</script>

<svelte:window onbeforeunload={(e) => transfers.some((t) => !t.done && !t.error) && e.preventDefault()} />

<input bind:this={filePicker} type="file" multiple hidden onchange={picked} />
<input bind:this={dirPicker} type="file" webkitdirectory hidden onchange={picked} />

{#snippet card(entry)}
	{const target = $derived(join(path, entry.name))}
	<li
		class={{ item: true, dir: entry.dir, selected: selected.includes(entry.name), over: entry.dir && over === target, moving: moving.includes(entry.name) }}
		draggable={canWrite}
		ondragstart={(e) => dragStart(e, entry)}
		ondragend={dragEnd}
		ondragover={(e) => entry.dir && dragOver(e, target)}
		ondragleave={(e) => !e.currentTarget.contains(e.relatedTarget) && (over = null)}
		ondrop={(e) => entry.dir && dropOn(e, target)}
		oncontextmenu={(e) => entryMenu(e, entry)}
	>
		<div class="head">
			<button
				class={{ tick: true, on: selected.includes(entry.name) }}
				role="checkbox"
				aria-checked={selected.includes(entry.name)}
				aria-label="Sélectionner {entry.name}"
				onclick={() => toggle(entry.name)}
			>
				{#if selected.includes(entry.name)}<Check size={16} />{:else}<FileIcon name={entry.name} dir={entry.dir} />{/if}
			</button>
			<button class="name" title={entry.name} onclick={(e) => clicked(e, entry)}>{entry.name}</button>
			{#if entry.shared}
				<button class="icon small" title="Voir les partages" aria-label="Partages de {entry.name}" onclick={() => (dialog = { type: 'share', entry })}><Share2 size={16} /></button>
			{/if}
			<span class="meta size">{entry.dir ? '' : formatSize(entry.size)}</span>
			<span class="meta date">{formatDate(entry.modified)}</span>
			<button class="icon small" aria-label="Actions sur {entry.name}" onclick={(e) => entryMenu(e, entry)}><EllipsisVertical size={18} /></button>
		</div>
		{#if view === 'grid' && !entry.dir}
			<button class="preview" tabindex="-1" aria-hidden="true" onclick={(e) => clicked(e, entry)}>
				<FileIcon name={entry.name} size={52} />
				{#if previewable.test(entry.name)}
					<img src={thumbUrl(space.id, target, entry.modified)} alt="" loading="lazy" draggable="false" onerror={(e) => e.currentTarget.remove()} />
				{/if}
			</button>
		{/if}
	</li>
{/snippet}

<div class="explorer">
	<div class="bar">
		<nav class="card crumbs" aria-label="Fil d'Ariane">
			<button
				class={{ crumb: true, over: over === '' }}
				onclick={() => navigate({ path: '' })}
				ondragover={(e) => dragOver(e, '')}
				ondragleave={() => (over = null)}
				ondrop={(e) => dropOn(e, '')}><House size={18} />{space.name}</button
			>
			{#each crumbs as crumb, i}
				{const target = $derived(crumbs.slice(0, i + 1).join('/'))}
				<ChevronRight size={16} class="muted" />
				<button
					class={{ crumb: true, over: over === target }}
					onclick={() => navigate({ path: target })}
					ondragover={(e) => dragOver(e, target)}
					ondragleave={() => (over = null)}
					ondrop={(e) => dropOn(e, target)}>{crumb}</button
				>
			{/each}
		</nav>
		<div class="card tools">
			<button class="icon" title="Actualiser" aria-label="Actualiser" onclick={refresh}><RefreshCw size={18} /></button>
		</div>
		<div class="card tools">
			<button
				class="link"
				onclick={() => localStorage.setItem('view', (view = view === 'grid' ? 'list' : 'grid'))}
			>
				{#if view === 'grid'}<List size={18} />Liste{:else}<LayoutGrid size={18} />Grille{/if}
			</button>
			<button
				class="link"
				onclick={(e) =>
					showMenu(
						e,
						Object.entries(sorts).map(([key, [label]]) => ({
							label,
							icon: ArrowDownUp,
							active: sort === key,
							run: () => localStorage.setItem('sort', (sort = key))
						}))
					)}><ArrowDownUp size={18} />Trier</button
			>
		</div>
	</div>

	{#if error}<p class="error" role="alert">{error}</p>{/if}

	<div class="main">
	<section
		class={{ content: true, dragging, list: view === 'list' }}
		aria-label="Contenu du dossier"
		ondragover={(e) => hasFiles(e) && (e.preventDefault(), (dragging = true))}
		ondragleave={(e) => !e.currentTarget.contains(e.relatedTarget) && (dragging = false)}
		ondrop={dropHere}
		oncontextmenu={(e) => canWrite && showMenu(e, newItems())}
	>
		{#if folders.length}
			<h3>Dossiers</h3>
			<ul>
				{#each folders as entry (entry.name)}{@render card(entry)}{/each}
			</ul>
		{/if}
		{#if files.length}
			<h3>Fichiers</h3>
			<ul>
				{#each files as entry (entry.name)}{@render card(entry)}{/each}
			</ul>
		{/if}
		{#if !entries.length && !loading && !error}
			<div class="empty muted">
				<FolderPlus size={44} />
				<p>Ce dossier est vide.{canWrite ? ' Déposez des fichiers ici ou utilisez « Nouveau ».' : ''}</p>
			</div>
		{/if}
	</section>
	{#if details}
		<Details
			{space}
			path={join(path, details)}
			name={details}
			{version}
			{canShare}
			onshare={() => (dialog = { type: 'share', entry: entries.find((e) => e.name === details) })}
			onclose={() => (details = null)}
		/>
	{/if}
	</div>
</div>

{#if transfers.length}
	<aside class="card" aria-label="Envois">
		<header>
			<strong>Envois {transfers.filter((t) => t.done).length}/{transfers.length}</strong>
			{#if transfers.every((t) => t.done || t.error)}<button class="icon" aria-label="Fermer" onclick={() => (transfers = [])}><X size={18} /></button>{/if}
		</header>
		{#each transfers as t}
			<div>
				<span class="ellipsis">{t.name}</span>
				{#if t.error}<span class="error">{t.error}</span>
				{:else}<progress max={t.size || 1} value={t.done ? t.size || 1 : t.sent}></progress>{/if}
			</div>
		{/each}
	</aside>
{/if}

{#if menu}<Menu {...menu} onclose={() => (menu = null)} />{/if}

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
{:else if dialog?.type === 'share'}
	<Modal title={`Partages de « ${dialog.entry.name} »`} onclose={() => (dialog = null)}>
		<SharePanel {space} {me} path={join(path, dialog.entry.name)} onchange={refresh} />
	</Modal>
{:else if dialog?.type === 'move'}
	<Modal title="Déplacer vers…" onclose={() => (dialog = null)}>
		<div class="stack">
			<p class="muted">{space.name}{dialog.dir ? ' / ' + dialog.dir : ''}</p>
			{#if dialog.dir}<button onclick={() => browse(dialog.dir.split('/').slice(0, -1).join('/'))}>↑ Dossier parent</button>{/if}
			{#each dialog.folders as f}<button onclick={() => browse(join(dialog.dir, f.name))}><FileIcon name={f.name} dir />{f.name}</button>{/each}
			<button class="primary" disabled={dialog.dir === path} onclick={() => moveTo(dialog.names, dialog.dir)}>Déplacer ici</button>
			{#if dialog.error}<p class="error">{dialog.error}</p>{/if}
		</div>
	</Modal>
{/if}

<style>
	.explorer {
		display: flex;
		flex-direction: column;
		gap: 0.7rem;
		flex: 1;
		min-height: 0;
	}
	.bar {
		display: flex;
		flex-wrap: wrap;
		gap: 0.7rem;
	}
	.crumbs,
	.tools {
		display: flex;
		align-items: center;
		padding: 0.25rem 0.4rem;
		gap: 0.2rem;
	}
	.crumbs {
		flex: 1;
		min-width: 12rem;
		flex-wrap: wrap;
		overflow-wrap: anywhere;
	}
	.crumb,
	.tools button.link {
		border: 0;
	}
	.over {
		outline: 2px solid var(--accent);
		background: var(--accent-soft) !important;
	}
	.main {
		flex: 1;
		display: flex;
		gap: 0.7rem;
		min-height: 60dvh;
	}
	.content {
		min-width: 0;
		flex: 1;
		background: var(--panel);
		border: 1px solid var(--line);
		border-radius: var(--radius);
		padding: 0.4rem 1.1rem 1.1rem;
	}
	.content.dragging {
		border: 2px dashed var(--accent);
	}
	h3 {
		font-size: 0.95rem;
		margin: 0.9rem 0 0.7rem;
	}
	ul {
		list-style: none;
		margin: 0;
		padding: 0;
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(13rem, 1fr));
		gap: 0.8rem;
	}
	.item {
		min-width: 0;
		background: var(--card);
		border: 1px solid transparent;
		border-radius: var(--radius);
		user-select: none;
	}
	.item:hover {
		background: var(--hover);
	}
	.item.selected {
		background: var(--accent-soft);
		border-color: var(--accent);
	}
	.item.moving {
		opacity: 0.45;
	}
	.head {
		display: flex;
		align-items: center;
		gap: 0.2rem;
		padding: 0.3rem 0.35rem;
	}
	.head button {
		border: 0;
		background: none;
	}
	.tick {
		width: 2.4rem;
		padding: 0;
		flex: none;
		border-radius: 999px;
	}
	.tick.on {
		color: var(--accent);
	}
	.name {
		display: block;
		flex: 1;
		min-width: 0;
		padding: 0 0.2rem;
		text-align: left;
		font-weight: 400;
		line-height: 2.4rem;
		overflow: hidden;
		white-space: nowrap;
		text-overflow: ellipsis;
	}
	.icon.small {
		width: 2rem;
		color: var(--muted);
	}
	.meta {
		display: none;
		color: var(--muted);
		font-size: 0.85rem;
		white-space: nowrap;
		text-align: right;
	}
	.preview {
		position: relative;
		display: flex;
		width: calc(100% - 0.7rem);
		aspect-ratio: 4 / 3;
		margin: 0 0.35rem 0.35rem;
		padding: 0;
		border: 0;
		border-radius: 9px;
		overflow: hidden;
		background: var(--panel);
	}
	.preview img {
		position: absolute;
		inset: 0;
		width: 100%;
		height: 100%;
		object-fit: cover;
	}
	.list ul {
		display: flex;
		flex-direction: column;
		gap: 0.15rem;
	}
	.list .item {
		background: transparent;
		border-radius: 8px;
	}
	.list .item:hover {
		background: var(--hover);
	}
	.list .item.selected {
		background: var(--accent-soft);
	}
	.list .meta {
		display: block;
	}
	.list .size {
		width: 6rem;
	}
	.list .date {
		width: 8rem;
	}
	.empty {
		display: flex;
		flex-direction: column;
		align-items: center;
		text-align: center;
		padding: 4rem 1rem;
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
		z-index: 30;
		width: min(22rem, calc(100vw - 2rem));
		max-height: 40dvh;
		overflow: auto;
		padding: 0.8rem;
		box-shadow: 0 8px 30px rgb(0 0 0 / 0.3);
	}
	aside header,
	aside div {
		display: flex;
		justify-content: space-between;
		align-items: center;
		gap: 0.8rem;
		padding: 0.2rem 0;
	}
	.ellipsis {
		overflow: hidden;
		white-space: nowrap;
		text-overflow: ellipsis;
	}
	progress {
		width: 7rem;
		flex: none;
	}
	@media (max-width: 40rem) {
		ul {
			grid-template-columns: repeat(2, minmax(0, 1fr));
			gap: 0.5rem;
		}
		.content {
			padding: 0.3rem 0.6rem 0.6rem;
		}
		.tick {
			width: 2rem;
		}
		.list ul {
			display: flex;
		}
		.list .date {
			display: none;
		}
		.list .size {
			width: auto;
		}
	}
</style>
