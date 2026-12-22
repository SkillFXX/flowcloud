// Copie les polices d'Excalidraw dans static/excalidraw : elles sont servies par FlowCloud lui-même
// (rien n'est demandé à un CDN). La police chinoise Xiaolai (13 Mo) n'est pas incluse.
import { cpSync, existsSync, mkdirSync, rmSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

const from = fileURLToPath(new URL('../node_modules/@excalidraw/excalidraw/dist/prod/fonts', import.meta.url));
const to = fileURLToPath(new URL('../static/excalidraw/fonts', import.meta.url));
if (!existsSync(from)) {
	console.warn('polices Excalidraw introuvables : npm install ?');
	process.exit(0);
}
rmSync(to, { recursive: true, force: true });
mkdirSync(to, { recursive: true });
cpSync(from, to, { recursive: true, filter: (src) => !src.includes('Xiaolai') });
