// Copies the Excalidraw fonts to static/excalidraw: FlowCloud serves them itself
// (nothing is requested from a CDN). The Chinese font Xiaolai (13 MB) is not included.
import { cpSync, existsSync, mkdirSync, rmSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

const from = fileURLToPath(new URL('../node_modules/@excalidraw/excalidraw/dist/prod/fonts', import.meta.url));
const to = fileURLToPath(new URL('../static/excalidraw/fonts', import.meta.url));
if (!existsSync(from)) {
	console.warn('Excalidraw fonts not found: npm install?');
	process.exit(0);
}
rmSync(to, { recursive: true, force: true });
mkdirSync(to, { recursive: true });
cpSync(from, to, { recursive: true, filter: (src) => !src.includes('Xiaolai') });
