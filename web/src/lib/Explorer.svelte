<script>
	import { t, spaceName } from './i18n.svelte.js';
	import { PackageOpen, Copy, Scissors, ClipboardPaste,
		ChevronRight, Download, EllipsisVertical, FilePlus2, Sparkles, PenTool, FileSpreadsheet, FileText, FolderInput, FolderPlus, FolderUp,
		House, LayoutGrid, List, Pencil, Presentation, RefreshCw, Share2, Trash2, Upload, ArrowDownUp, ExternalLink, Check, X, Info, Pin, PinOff, Star, StarOff
	} from '@lucide/svelte';
	import { api, features, join, contentUrl, thumbUrl, openFile, setStar, formatSize, formatDate } from './api.js';
	import { sendFiles, runTask } from './transfers.svelte.js';
	import { busy, primary } from './keys.js';
	import { shell, clipboard, findPin, loadPins, togglePin } from './shell.svelte.js';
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
	const officeFile = /\.(docx?|xlsx?|pptx?|odt|ods|odp|rtf|csv)$/i; // vignette faite par OnlyOffice

	const byName = (a, b) => a.name.localeCompare(b.name, 'fr', { numeric: true });
	const sorts = {
		name: [t('common.name'), byName],
		date: [t('files.sort_date'), (a, b) => new Date(b.modified) - new Date(a.modified) || byName(a, b)],
		size: [t('files.sort_size'), (a, b) => b.size - a.size || byName(a, b)]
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

	// Assemble des groupes d'actions en les séparant d'un trait ; les groupes vides disparaissent.
	const sections = (...groups) =>
		groups
			.map((g) => g.filter(Boolean))
			.filter((g) => g.length)
			.flatMap((g, i) => (i ? [{ separator: true }, ...g] : g));

	const newItems = () =>
		sections(
			[
				{ label: t('files.upload_files'), icon: Upload, run: () => filePicker.click() },
				{ label: t('files.upload_folder'), icon: FolderUp, run: () => dirPicker.click() }
			],
			[
				{ label: t('files.new_folder'), icon: FolderPlus, run: () => (dialog = { type: 'folder', name: '' }) },
				{ label: t('files.new_file'), icon: FilePlus2, run: () => (dialog = { type: 'file', name: '' }) }
			],
			// Sans OnlyOffice, on ne peut pas créer ni modifier de documents bureautiques.
			features.office
				? [
						{ label: t('files.new_text'), icon: FileText, run: () => newDocument('docx') },
						{ label: t('files.new_sheet'), icon: FileSpreadsheet, run: () => newDocument('xlsx') },
						{ label: t('files.new_slides'), icon: Presentation, run: () => newDocument('pptx') }
					]
				: [],
			features.draw ? [{ label: t('files.new_drawing'), icon: PenTool, run: () => newDocument('excalidraw') }] : []
		);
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
						one && { label: t('common.open'), icon: ExternalLink, run: () => open(one) },
						{ label: t('common.download'), icon: Download, href: downloadUrl(names) },
						one && canWrite && isZip(one) && extractItem(one),
						one && canShare && { label: t('common.share'), icon: Share2, run: () => (dialog = { type: 'share', entry: one }) },
						one && canWrite && { label: t('common.rename'), icon: Pencil, run: () => (dialog = { type: 'rename', from: one.name, name: one.name }) },
						{ label: t('files.copy_key'), icon: Copy, run: () => copy(names) },
						canWrite && { label: t('files.cut_key'), icon: Scissors, run: () => copy(names, true) },
						canWrite && { label: t('files.move'), icon: FolderInput, run: () => startMove(names) },
						one && { label: t('files.details'), icon: Info, run: () => (details = one.name) },
						canWrite && { label: t('files.trash'), icon: Trash2, danger: true, run: () => remove(names) }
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

	const isZip = (entry) => !entry.dir && /\.zip$/i.test(entry.name);

	// L'extraction apparaît dans la liste en bas à droite, comme un envoi.
	async function extract(name) {
		const [id, target, dir] = [space.id, join(path, name), path];
		selected = [];
		try {
			await runTask(t('files.extracting', { name }), () => api('POST', `/spaces/${id}/extract`, { path: target }));
		} catch {
			// l'erreur est affichée dans la liste
		}
		if (id === space.id && dir === path) await refresh();
	}
	const extractItem = (entry) => ({
		label: t('files.extract'),
		icon: PackageOpen,
		run: () => extract(entry.name)
	});

	// Copier ou couper se souvient des éléments ; coller les copie ici, ou les déplace s'ils étaient coupés.
	function copy(names, cut = false) {
		Object.assign(clipboard, { space: String(space.id), dir: path, names: [...names], cut });
		error = '';
	}
	const cutHere = $derived(clipboard.cut && clipboard.space === String(space.id) && clipboard.dir === path ? clipboard.names : []);

	async function paste(dir = path) {
		if (!canWrite || !clipboard.names.length) return;
		const { space: from, dir: source, names, cut } = clipboard;
		if (cut && from !== String(space.id)) {
			error = t('files.cut_paste_same_space');
			return;
		}
		const [id, here] = [space.id, path];
		error = '';
		const failures = [];
		if (cut) {
			for (const n of names) {
				if (source === dir) continue;
				try {
					await api('POST', `/spaces/${id}/move`, { from: join(source, n), to: join(dir, n) });
				} catch (e) {
					failures.push(`${n} : ${e.message}`);
				}
			}
			Object.assign(clipboard, { names: [], cut: false });
		} else {
			await Promise.all(
				names.map((n) =>
					runTask(t('files.copying', { name: n }), () => api('POST', `/spaces/${id}/copy`, { space: from, from: join(source, n), to: dir })).catch(() => {})
				)
			);
		}
		if (failures.length) error = failures.join(' · ');
		if (id === space.id && here === path) {
			selected = [];
			await refresh();
		}
	}
	const pasteItem = (dir) =>
		canWrite && clipboard.names.length && {
			label: dir === path ? t('files.paste') : t('files.paste_here'),
			icon: ClipboardPaste,
			run: () => paste(dir)
		};

	function keydown(event) {
		if (busy(event) || menu) return;
		const names = [...selected];
		if (primary(event)) {
			const key = event.key.toLowerCase();
			if (key === 'a') {
				event.preventDefault();
				selected = entries.map((e) => e.name);
			} else if (key === 'c' && names.length) {
				event.preventDefault();
				copy(names);
			} else if (key === 'x' && names.length && canWrite) {
				event.preventDefault();
				copy(names, true);
			} else if (key === 'v' && clipboard.names.length && canWrite) {
				event.preventDefault();
				paste();
			}
			return;
		}
		if (event.ctrlKey || event.metaKey || event.altKey) return;
		if (event.key === 'Escape') {
			if (selected.length) selected = [];
			else details = null;
		} else if (event.key === 'Delete' && names.length && canWrite) {
			event.preventDefault();
			remove(names);
		} else if (event.key === 'F2' && names.length === 1 && canWrite) {
			event.preventDefault();
			dialog = { type: 'rename', from: names[0], name: names[0] };
		} else if (event.key === 'Enter' && names.length === 1 && !/^(BUTTON|A)$/.test(event.target.tagName)) {
			const entry = entries.find((e) => e.name === names[0]);
			if (entry) open(entry);
		}
	}

	// Sélection par zone : on appuie dans le vide et on glisse pour entourer des éléments.
	let zone = $state(null); // { x, y, w, h } en pixels de la fenêtre, pendant le tracé
	let content;

	function zoneStart(event) {
		if (event.button !== 0 || event.pointerType !== 'mouse' || event.target.closest('.item, button, a, input, select')) return;
		const [x0, y0] = [event.pageX, event.pageY];
		const base = event.ctrlKey || event.metaKey || event.shiftKey ? [...selected] : [];
		const boxes = [...content.querySelectorAll('li.item')].map((li) => {
			const r = li.getBoundingClientRect();
			return { name: li.dataset.name, x: r.left + scrollX, y: r.top + scrollY, w: r.width, h: r.height };
		});
		let moved = false;
		const move = (e) => {
			const [x, y, w, h] = [Math.min(x0, e.pageX), Math.min(y0, e.pageY), Math.abs(e.pageX - x0), Math.abs(e.pageY - y0)];
			if (!moved && w < 5 && h < 5) return;
			moved = true;
			zone = { x: x - scrollX, y: y - scrollY, w, h };
			const hit = boxes.filter((b) => b.x < x + w && b.x + b.w > x && b.y < y + h && b.y + b.h > y).map((b) => b.name);
			selected = [...new Set([...base, ...hit])];
		};
		const end = () => {
			removeEventListener('pointermove', move);
			removeEventListener('pointerup', end);
			removeEventListener('pointercancel', end);
			zone = null;
			// Un simple clic dans le vide désélectionne.
			if (!moved && !base.length) selected = [];
		};
		addEventListener('pointermove', move);
		addEventListener('pointerup', end);
		addEventListener('pointercancel', end);
		event.preventDefault(); // pas de sélection de texte pendant le tracé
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
		showMenu(
			event,
			sections(
				[one && { label: t('common.open'), icon: ExternalLink, run: () => open(entry) }, one && canWrite && isZip(entry) && extractItem(entry)],
				[
					{
						label: entry.dir || !one ? t('files.download_zip') : t('common.download'),
						icon: Download,
						href: downloadUrl(names)
					},
					one && canShare && { label: t('common.share'), icon: Share2, run: () => (dialog = { type: 'share', entry }) },
					one && entry.dir && pinItem(join(path, entry.name)),
					one && starItem(entry),
					one && !entry.dir && features.ai && summarizable(entry.name) && { label: t('ai.summarize'), icon: Sparkles, run: () => summarize(entry) }
				],
				[
					one && canWrite && { label: t('common.rename'), icon: Pencil, run: () => (dialog = { type: 'rename', from: entry.name, name: entry.name }) },
					{ label: t('files.copy'), icon: Copy, run: () => copy(names) },
					canWrite && { label: t('files.cut'), icon: Scissors, run: () => copy(names, true) },
					one && entry.dir && pasteItem(join(path, entry.name)),
					canWrite && { label: t('files.move_to'), icon: FolderInput, run: () => startMove(names) }
				],
				[
					{ label: selected.includes(entry.name) ? t('files.deselect') : t('files.select'), icon: Check, run: () => toggle(entry.name) },
					one && { label: t('files.see_details'), icon: Info, run: () => (details = entry.name) }
				],
				[canWrite && { label: t('files.trash'), icon: Trash2, danger: true, run: () => remove(names) }]
			)
		);
	}

	// Tout ce qui peut contenir du texte ; le serveur refuse le reste.
	const summarizable = (name) => !/\.(jpe?g|png|gif|webp|avif|bmp|svg|heic|mp[34]|mov|webm|mkv|avi|m4[av]|ogg|wav|flac|zip|tar|gz|7z|rar)$/i.test(name);

	async function summarize(entry) {
		dialog = { type: 'summary', name: entry.name, text: '', loading: true, error: '' };
		const current = dialog;
		try {
			const out = await api('POST', `/spaces/${space.id}/summary?path=${encodeURIComponent(join(path, entry.name))}`);
			current.text = out.summary;
			current.truncated = out.truncated;
		} catch (e) {
			current.error = e.message;
		}
		current.loading = false;
	}

	const starItem = (entry) => ({
		label: entry.starred ? t('marks.unstar') : t('marks.star'),
		icon: entry.starred ? StarOff : Star,
		run: () => run(() => setStar(space.id, join(path, entry.name), !entry.starred))
	});

	function pinItem(target) {
		const pinned = !!findPin(space.id, target);
		return {
			label: pinned ? t('files.unpin') : t('files.pin'),
			icon: pinned ? PinOff : Pin,
			run: () => togglePin(space.id, target).catch((e) => (error = e.message))
		};
	}

	function submitName(event) {
		event.preventDefault();
		const name = dialog.name.trim();
		if (!name || name.includes('/')) return (dialog.error = t('files.invalid_name'));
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
		if (!name || name.includes('/')) return (dialog.error = t('files.invalid_name'));
		const [spaceId, dir, ext] = [space.id, path, dialog.ext];
		let created;
		await run(async () => (created = await api('POST', `/spaces/${spaceId}/documents`, { path: join(dir, `${name}.${ext}`) })));
		if (created) openFile(spaceId, join(dir, created.name), created.name);
	}

	async function createFile(event) {
		event.preventDefault();
		const name = dialog.name.trim();
		if (!name || name.includes('/')) return (dialog.error = t('files.invalid_name'));
		const [spaceId, dir] = [space.id, path];
		let created;
		await run(async () => (created = await api('POST', `/spaces/${spaceId}/documents`, { path: join(dir, name) })));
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
		const list = items.map(({ file, dir }) => ({ file, directory: dir ? join(target, dir) : target }));
		// Les fichiers qui existent déjà : remplacer, ignorer ou garder les deux.
		const names = new Map();
		for (const { directory } of list) {
			if (names.has(directory)) continue;
			const entries = await api('GET', `/spaces/${space.id}/files?path=${encodeURIComponent(directory)}`).catch(() => []);
			names.set(directory, new Set(entries.filter((e) => !e.dir).map((e) => e.name)));
		}
		const clashes = list.filter((it) => names.get(it.directory).has(it.file.name));
		let choice = 'both';
		if (clashes.length) {
			choice = await new Promise((resolve) => (dialog = { type: 'clash', names: clashes.map((c) => c.file.name), resolve }));
			dialog = null;
			if (!choice) return;
		}
		const out = list.filter((it) => !(choice === 'skip' && clashes.includes(it)));
		for (const it of clashes) it.replace = choice === 'replace';
		if (out.length) sendFiles(space.id, out, refresh);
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

<input bind:this={filePicker} type="file" multiple hidden onchange={picked} />
<input bind:this={dirPicker} type="file" webkitdirectory hidden onchange={picked} />

{#snippet card(entry)}
	{const target = $derived(join(path, entry.name))}
	<li
		data-name={entry.name}
		class={{ item: true, dir: entry.dir, selected: selected.includes(entry.name), over: entry.dir && over === target, moving: moving.includes(entry.name) || cutHere.includes(entry.name) }}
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
				aria-label={t('files.select_name', { name: entry.name })}
				onclick={() => toggle(entry.name)}
			>
				{#if selected.includes(entry.name)}<Check size={16} />{:else}<FileIcon name={entry.name} dir={entry.dir} />{/if}
			</button>
			<button class="name" title={entry.name} onclick={(e) => clicked(e, entry)}>{entry.name}</button>
			{#if entry.starred}<span class="star" title={t('nav.favorites')}><Star size={15} fill="currentColor" /></span>{/if}
			{#if entry.shared}
				<button class="icon small" title={t('files.see_shares')} aria-label={t('files.shares_of', { name: entry.name })} onclick={() => (dialog = { type: 'share', entry })}><Share2 size={16} /></button>
			{/if}
			<span class="meta size">{entry.dir ? '' : formatSize(entry.size)}</span>
			<span class="meta date">{formatDate(entry.modified)}</span>
			<button class="icon small" aria-label={t('files.actions_on', { name: entry.name })} onclick={(e) => entryMenu(e, entry)}><EllipsisVertical size={18} /></button>
		</div>
		{#if view === 'grid' && !entry.dir}
			<button class="preview" tabindex="-1" aria-hidden="true" onclick={(e) => clicked(e, entry)}>
				<FileIcon name={entry.name} size={52} />
				{#if previewable.test(entry.name) || (features.office && officeFile.test(entry.name))}
					<img src={thumbUrl(space.id, target, entry.modified)} alt="" loading="lazy" draggable="false" onload={(e) => e.currentTarget.parentElement.classList.add('ready')} onerror={(e) => e.currentTarget.remove()} />
				{/if}
			</button>
		{/if}
	</li>
{/snippet}

<svelte:window onkeydown={keydown} />

<div class="explorer">
	<div class="bar">
		<nav class="card crumbs" aria-label={t('files.breadcrumb')}>
			<button
				class={{ crumb: true, over: over === '' }}
				onclick={() => navigate({ path: '' })}
				ondragover={(e) => dragOver(e, '')}
				ondragleave={() => (over = null)}
				ondrop={(e) => dropOn(e, '')}><House size={18} />{spaceName(space.name)}</button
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
			<button class="icon" title={t('files.refresh')} aria-label={t('files.refresh')} onclick={refresh}><RefreshCw size={18} /></button>
		</div>
		<div class="card tools">
			<button
				class="link"
				onclick={() => localStorage.setItem('view', (view = view === 'grid' ? 'list' : 'grid'))}
			>
				{#if view === 'grid'}<List size={18} />{t('files.view_list')}{:else}<LayoutGrid size={18} />{t('files.view_grid')}{/if}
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
					)}><ArrowDownUp size={18} />{t('files.sort')}</button
			>
		</div>
	</div>

	{#if error}<p class="error" role="alert">{error}</p>{/if}

	<div class="main">
	<section
		class={{ content: true, dragging, list: view === 'list' }}
		aria-label={t('files.content')}
		bind:this={content}
		onpointerdown={zoneStart}
		ondragover={(e) => hasFiles(e) && (e.preventDefault(), (dragging = true))}
		ondragleave={(e) => !e.currentTarget.contains(e.relatedTarget) && (dragging = false)}
		ondrop={dropHere}
		oncontextmenu={(e) => canWrite && showMenu(e, sections(newItems(), [pasteItem(path)]))}
	>
		{#if folders.length}
			<h3>{t('files.folders')}</h3>
			<ul>
				{#each folders as entry (entry.name)}{@render card(entry)}{/each}
			</ul>
		{/if}
		{#if files.length}
			<h3>{t('files.files')}</h3>
			<ul>
				{#each files as entry (entry.name)}{@render card(entry)}{/each}
			</ul>
		{/if}
		{#if !entries.length && !loading && !error}
			<div class="empty muted">
				<FolderPlus size={44} />
				<p>{t('files.empty')}{canWrite ? ' ' + t('files.empty_hint') : ''}</p>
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
			onchange={refresh}
		/>
	{/if}
	</div>
</div>

{#if zone}<div class="zone" style:left="{zone.x}px" style:top="{zone.y}px" style:width="{zone.w}px" style:height="{zone.h}px"></div>{/if}

{#if menu}<Menu {...menu} onclose={() => (menu = null)} />{/if}

{#if dialog?.type === 'folder' || dialog?.type === 'rename'}
	<Modal title={dialog.type === 'folder' ? t('files.new_folder') : t('common.rename')} onclose={() => (dialog = null)}>
		<form onsubmit={submitName}>
			<!-- svelte-ignore a11y_autofocus -->
			<input type="text" aria-label={t('common.name')} required autofocus bind:value={dialog.name} />
			<button class="primary">{t('common.confirm')}</button>
		</form>
		{#if dialog.error}<p class="error">{dialog.error}</p>{/if}
	</Modal>
{:else if dialog?.type === 'clash'}
	<Modal title={t('clash.title', { count: dialog.names.length })} onclose={() => dialog.resolve(null)}>
		<ul class="clash">
			{#each dialog.names.slice(0, 5) as name}<li>{name}</li>{/each}
			{#if dialog.names.length > 5}<li class="muted">{t('clash.more', { count: dialog.names.length - 5 })}</li>{/if}
		</ul>
		<div class="actions">
			<button class="primary" onclick={() => dialog.resolve('replace')}>{t('clash.replace')}</button>
			<button onclick={() => dialog.resolve('both')}>{t('clash.both')}</button>
			<button onclick={() => dialog.resolve('skip')}>{t('clash.skip')}</button>
		</div>
	</Modal>
{:else if dialog?.type === 'summary'}
	<Modal title={t('ai.summary_of', { name: dialog.name })} onclose={() => (dialog = null)}>
		{#if dialog.loading}
			<p class="muted">{t('ai.working')}</p>
		{:else if dialog.error}
			<p class="error">{dialog.error}</p>
		{:else}
			<p class="summary">{dialog.text}</p>
			{#if dialog.truncated}<p class="muted">{t('ai.truncated')}</p>{/if}
			<p class="muted">{t('ai.generated')}</p>
		{/if}
	</Modal>
{:else if dialog?.type === 'file'}
	<Modal title={t('files.new_file')} onclose={() => (dialog = null)}>
		<form onsubmit={createFile}>
			<!-- svelte-ignore a11y_autofocus -->
			<input type="text" aria-label={t('common.name')} placeholder={t('files.file_placeholder')} required autofocus bind:value={dialog.name} />
			<button class="primary">{t('common.create')}</button>
		</form>
		{#if dialog.error}<p class="error">{dialog.error}</p>{/if}
	</Modal>
{:else if dialog?.type === 'document'}
	<Modal title={t('files.new_document')} onclose={() => (dialog = null)}>
		<form onsubmit={createDocument}>
			<!-- svelte-ignore a11y_autofocus -->
			<input type="text" aria-label={t('common.name')} placeholder={t('common.name')} required autofocus bind:value={dialog.name} />
			<select aria-label={t('common.type')} bind:value={dialog.ext}>
				<option value="docx">{t('files.type_docx')}</option>
				<option value="xlsx">{t('files.type_xlsx')}</option>
				<option value="pptx">{t('files.type_pptx')}</option>
				{#if features.draw}<option value="excalidraw">{t('files.new_drawing')}</option>{/if}
			</select>
			<button class="primary">{t('common.create')}</button>
		</form>
		{#if dialog.error}<p class="error">{dialog.error}</p>{/if}
	</Modal>
{:else if dialog?.type === 'share'}
	<Modal title={t('files.shares_title', { name: dialog.entry.name })} onclose={() => (dialog = null)}>
		<SharePanel {space} {me} path={join(path, dialog.entry.name)} onchange={refresh} />
	</Modal>
{:else if dialog?.type === 'move'}
	<Modal title={t('files.move_to')} onclose={() => (dialog = null)}>
		<div class="stack">
			<p class="muted">{spaceName(space.name)}{dialog.dir ? ' / ' + dialog.dir : ''}</p>
			{#if dialog.dir}<button onclick={() => browse(dialog.dir.split('/').slice(0, -1).join('/'))}>{t('files.parent_folder')}</button>{/if}
			{#each dialog.folders as f}<button onclick={() => browse(join(dialog.dir, f.name))}><FileIcon name={f.name} dir />{f.name}</button>{/each}
			<button class="primary" disabled={dialog.dir === path} onclick={() => moveTo(dialog.names, dialog.dir)}>{t('files.move_here')}</button>
			{#if dialog.error}<p class="error">{dialog.error}</p>{/if}
		</div>
	</Modal>
{/if}

<style>
	.star {
		display: inline-flex;
		flex: none;
		color: var(--accent);
	}
	.summary {
		white-space: pre-wrap;
	}
	.clash {
		margin: 0 0 1rem;
		padding-left: 1.2rem;
		word-break: break-all;
	}
	.actions {
		display: flex;
		flex-wrap: wrap;
		gap: 0.5rem;
	}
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
	.zone {
		position: fixed;
		z-index: 10;
		pointer-events: none;
		background: color-mix(in srgb, var(--accent) 22%, transparent);
		border: 1px solid var(--accent);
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
	/* L'icône ne sert que tant que l'aperçu manque : derrière une image transparente, elle resterait visible. */
	.preview.ready :global(svg) {
		display: none;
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
