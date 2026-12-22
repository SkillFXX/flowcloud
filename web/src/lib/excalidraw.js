// Excalidraw (React) monté dans un élément de la page. Ce module est chargé à la demande, à l'ouverture
// d'un dessin : le reste de l'interface n'embarque pas React.
import { createElement } from 'react';
import { createRoot } from 'react-dom/client';
import { Excalidraw, serializeAsJSON } from '@excalidraw/excalidraw';
import '@excalidraw/excalidraw/index.css';

// Langues d'Excalidraw : le code court du compte, complété quand Excalidraw attend une région.
const langCodes = { fr: 'fr-FR', de: 'de-DE', es: 'es-ES', zh: 'zh-CN', pt: 'pt-PT', ja: 'ja-JP', ko: 'ko-KR' };

export function mount(el, { data, dark, lang, readOnly, onchange }) {
	// Les polices sont servies par FlowCloud (voir scripts/copy-excalidraw-assets.mjs), pas par un CDN.
	window.EXCALIDRAW_ASSET_PATH = '/excalidraw/';
	let initial = null;
	if (data.trim()) {
		const scene = JSON.parse(data);
		initial = { elements: scene.elements ?? [], appState: { ...scene.appState, collaborators: new Map() }, files: scene.files ?? {}, scrollToContent: true };
	}
	const root = createRoot(el);
	const props = { initialData: initial, langCode: langCodes[lang] ?? lang, viewModeEnabled: readOnly, UIOptions: { canvasActions: { loadScene: false, saveToActiveFile: false, toggleTheme: false } } };
	const render = (isDark) =>
		root.render(
			createElement(Excalidraw, {
				...props,
				theme: isDark ? 'dark' : 'light',
				onChange: (elements, appState, files) => onchange(() => serializeAsJSON(elements, appState, files, 'local'))
			})
		);
	render(dark);
	return { theme: render, destroy: () => root.unmount() };
}
