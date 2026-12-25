// Excalidraw (React) monté dans un élément de la page. Ce module est chargé à la demande, à l'ouverture
// d'un dessin : le reste de l'interface n'embarque pas React.
import { createElement } from 'react';
import { createRoot } from 'react-dom/client';
import { CaptureUpdateAction, Excalidraw, hashElementsVersion, reconcileElements, restoreElements, serializeAsJSON } from '@excalidraw/excalidraw';
import '@excalidraw/excalidraw/index.css';
import { connect } from './live.js';

// Langues d'Excalidraw : le code court du compte, complété quand Excalidraw attend une région.
const langCodes = { fr: 'fr-FR', de: 'de-DE', es: 'es-ES', zh: 'zh-CN', pt: 'pt-PT', ja: 'ja-JP', ko: 'ko-KR' };
const colors = ['#4dabf7', '#ff8787', '#69db7c', '#ffd43b', '#da77f2', '#ffa94d', '#38d9a9', '#f783ac'];

// Limite les envois à un par intervalle, sans perdre le dernier.
function throttle(ms, fn) {
	let timer = null;
	let args = null;
	const flush = () => {
		clearTimeout(timer);
		timer = null;
		if (args) {
			const a = args;
			args = null;
			fn(...a);
			timer = setTimeout(flush, ms);
		}
	};
	const call = (...a) => {
		args = a;
		if (!timer) flush();
	};
	call.flush = flush;
	return call;
}

// onchange(serialize) : le dessin a changé, chez soi ou chez un autre. onleader(oui) : c'est à nous
// d'enregistrer, ou à un autre participant.
export function mount(el, { space, path, data, dark, lang, readOnly, onchange, onleader }) {
	// Les polices sont servies par FlowCloud (voir scripts/copy-excalidraw-assets.mjs), pas par un CDN.
	window.EXCALIDRAW_ASSET_PATH = '/excalidraw/';
	let initial = null;
	if (data.trim()) {
		const scene = JSON.parse(data);
		initial = { elements: scene.elements ?? [], appState: { ...scene.appState, collaborators: new Map() }, files: scene.files ?? {}, scrollToContent: true };
	}

	let api = null;
	let live = null;
	let me = 0;
	let people = new Map(); // participant -> ce qu'Excalidraw en montre
	const known = new Map(); // élément -> version déjà connue des autres
	const sentFiles = new Set();
	let background;
	let shown = null; // ce qui est enregistré dans le fichier a-t-il changé ?

	// Envoie les éléments, images et fond que les autres n'ont pas ; tout, vers un arrivant ou après une coupure.
	function share(to = 0, all = false) {
		if (!api || !live || readOnly) return;
		const elements = api.getSceneElementsIncludingDeleted().filter((e) => all || known.get(e.id) !== e.version);
		const files = Object.values(api.getFiles()).filter((f) => all || !sentFiles.has(f.id));
		const bg = api.getAppState().viewBackgroundColor;
		if (!elements.length && !files.length && bg === background && !all) return;
		if (!live.send({ type: 'scene', to, data: { elements, files, background: bg } })) return;
		if (to) return; // les autres n'ont pas reçu cet envoi
		for (const e of elements) known.set(e.id, e.version);
		for (const f of files) sentFiles.add(f.id);
		background = bg;
	}
	const shareSoon = throttle(100, share);

	function receive({ data: scene }) {
		if (!api) return;
		const files = (scene.files ?? []).filter((f) => !sentFiles.has(f.id));
		for (const f of files) sentFiles.add(f.id);
		if (files.length) api.addFiles(files);
		const remote = restoreElements(scene.elements ?? [], null);
		for (const e of remote) known.set(e.id, e.version);
		const elements = reconcileElements(api.getSceneElementsIncludingDeleted(), remote, api.getAppState());
		const appState = scene.background && scene.background !== api.getAppState().viewBackgroundColor ? { viewBackgroundColor: scene.background } : undefined;
		if (scene.background) background = scene.background;
		// Annuler (Ctrl+Z) ne défait que ses propres gestes.
		api.updateScene({ elements, ...(appState && { appState }), captureUpdate: CaptureUpdateAction.NEVER });
	}

	const showPeople = () => api?.updateScene({ collaborators: new Map(people) });
	const sendPointer = throttle(60, (pointer, button) =>
		live?.send({ type: 'pointer', data: { pointer, button, selected: api.getAppState().selectedElementIds } })
	);

	function start() {
		background = api.getAppState().viewBackgroundColor;
		// Le fichier ouvert est commun à tous : inutile de le renvoyer.
		for (const e of api.getSceneElementsIncludingDeleted()) known.set(e.id, e.version);
		for (const id of Object.keys(api.getFiles())) sentFiles.add(id);
		live = connect(space, path, {
			welcome(id, again) {
				me = id;
				if (again) share(0, true);
				else share();
			},
			join: ({ id }) => share(id, true),
			peers({ peers, leader }) {
				const next = new Map();
				for (const p of peers) {
					if (p.id === me) continue;
					const color = colors[p.id % colors.length];
					next.set(String(p.id), { ...people.get(String(p.id)), id: String(p.id), username: p.name, color: { background: color, stroke: color } });
				}
				people = next;
				showPeople();
				onleader(!!leader);
			},
			scene: receive,
			pointer({ from, data: { pointer, button, selected } }) {
				const p = people.get(String(from));
				if (!p) return;
				people.set(String(from), { ...p, pointer, button, selectedElementIds: selected });
				showPeople();
			},
			lost() {
				people = new Map();
				showPeople();
				onleader(!readOnly);
			}
		});
	}

	const root = createRoot(el);
	const props = {
		initialData: initial,
		langCode: langCodes[lang] ?? lang,
		viewModeEnabled: readOnly,
		isCollaborating: true,
		UIOptions: { canvasActions: { loadScene: false, saveToActiveFile: false, toggleTheme: false } },
		excalidrawAPI: (a) => (api = a),
		onPointerUpdate: ({ pointer, button }) => !readOnly && people.size && sendPointer(pointer, button),
		onChange(elements, appState, files) {
			// Appelé aussi quand un curseur bouge : seul ce qui va dans le fichier compte.
			const key = [hashElementsVersion(elements), appState.viewBackgroundColor, appState.gridModeEnabled, appState.gridSize, appState.gridStep, Object.keys(files).length].join();
			if (key === shown) return;
			const first = shown === null;
			shown = key;
			onchange(() => serializeAsJSON(api.getSceneElementsIncludingDeleted(), api.getAppState(), api.getFiles(), 'local'));
			if (first) start();
			else shareSoon();
		}
	};
	const render = (isDark) => root.render(createElement(Excalidraw, { ...props, theme: isDark ? 'dark' : 'light' }));
	render(dark);
	return {
		theme: render,
		destroy() {
			shareSoon.flush();
			live?.close();
			root.unmount();
		}
	};
}
