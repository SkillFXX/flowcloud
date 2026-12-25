import { goto } from '$app/navigation';
import { i18n, t } from './i18n.svelte.js';

const headers = { 'X-FlowCloud': '1' };

async function check(res) {
	if (res.ok) return res;
	const body = await res.json().catch(() => ({}));
	// Session expirée ou fermée ailleurs : recharger ramène à la page de connexion.
	const path = new URL(res.url).pathname;
	if (res.status === 401 && path !== '/api/login' && !path.startsWith('/api/public/')) location.reload();
	const err = new Error(body.error || t('error.http', { status: res.status }));
	err.status = res.status;
	throw err;
}

export async function api(method, url, body) {
	const sent = fetch('/api' + url, { method, headers, body: body === undefined ? undefined : JSON.stringify(body) });
	const res = await check(
		await sent.catch(() => {
			throw Object.assign(new Error(t('error.offline')), { offline: true });
		})
	);
	return res.headers.get('Content-Type')?.startsWith('application/json') ? res.json() : null;
}

export const join = (dir, name) => (dir ? `${dir}/${name}` : name);

export const contentUrl = (space, path, download = false) =>
	`/api/spaces/${space}/content?path=${encodeURIComponent(path)}${download ? '&download=1' : ''}`;

export function formatSize(n) {
	const units = t('format.units').split(',');
	let i = 0;
	while (n >= 1024 && i < units.length - 1) {
		n /= 1024;
		i++;
	}
	return `${n.toLocaleString(i18n.locale, { maximumFractionDigits: i ? 1 : 0 })} ${units[i]}`;
}

export const formatDate = (d) => new Date(d).toLocaleDateString(i18n.locale, { dateStyle: 'medium' });

const CHUNK = 8 * 1024 * 1024;
const b64 = (s) => btoa(String.fromCharCode(...new TextEncoder().encode(s)));

// Envoi par morceaux (protocole tus) : après une coupure, on reprend où on en était.
// fetch ne dit pas où en est un envoi : XMLHttpRequest, si, et la barre avance dans un même morceau.
function patch(url, offset, body, onProgress) {
	return new Promise((resolve, reject) => {
		const x = new XMLHttpRequest();
		x.open('PATCH', url);
		for (const [k, v] of Object.entries({ ...headers, 'Upload-Offset': String(offset), 'Content-Type': 'application/offset+octet-stream' })) x.setRequestHeader(k, v);
		x.upload.onprogress = (e) => onProgress(Math.min(e.loaded, body.size));
		x.onerror = x.onabort = x.ontimeout = () => reject(new Error(t('error.offline')));
		x.onload = () => {
			const empty = x.status === 204 || x.status === 304;
			const res = new Response(empty ? null : x.responseText, { status: x.status, headers: { 'Upload-Offset': x.getResponseHeader('Upload-Offset') ?? '' } });
			Object.defineProperty(res, 'url', { value: x.responseURL }); // lu par check
			resolve(res);
		};
		x.send(body);
	});
}

export async function upload(space, directory, file, onProgress, replace = false) {
	const created = await check(
		await fetch(`/api/spaces/${space}/uploads`, {
			method: 'POST',
			headers: {
				...headers,
				'Upload-Length': String(file.size),
				'Upload-Metadata': `filename ${b64(file.name)},directory ${b64(directory)}${replace ? ',replace ' + b64('1') : ''}`
			}
		})
	);
	const url = created.headers.get('Location');
	let offset = 0;
	let failures = 0;
	while (offset < file.size) {
		try {
			const res = await check(await patch(url, offset, file.slice(offset, offset + CHUNK), (n) => onProgress(offset + n)));
			offset = Number(res.headers.get('Upload-Offset'));
			failures = 0;
			onProgress(offset);
		} catch (e) {
			const permanent = e.status && e.status < 500 && e.status !== 409 && e.status !== 423;
			if (permanent || ++failures > 6) throw e;
			await new Promise((r) => setTimeout(r, 1000 * 2 ** (failures - 1)));
			try {
				const head = await check(await fetch(url, { method: 'HEAD' }));
				offset = Number(head.headers.get('Upload-Offset'));
			} catch {
				// toujours hors ligne : on réessaie au tour suivant
			}
		}
	}
}

// Renseigné au chargement : OnlyOffice est-il configuré sur ce serveur ?
export const features = { office: false, content: true, webdav: false, ai: false, draw: false, mail: false, meaning: false };

export const thumbUrl = (space, path, version = '') =>
	`/api/spaces/${space}/thumb?path=${encodeURIComponent(path)}&v=${encodeURIComponent(version)}`;

// Les types de fichiers qui peuvent avoir une vignette ; les documents bureautiques passent par OnlyOffice.
const previewable = /\.(jpe?g|png|gif|webp|avif|heic|heif|tiff?|pdf|mp4|mov|m4v|webm|avi|mkv)$/i;
const officeFile = /\.(docx?|xlsx?|pptx?|odt|ods|odp|rtf|csv)$/i;
export const thumbOf = (space, path, { name, dir, modified }) =>
	!dir && (previewable.test(name) || (features.office && officeFile.test(name))) ? thumbUrl(space, path, modified) : '';

export const fileUrl = (space, path, name = path) =>
	`/edit?space=${space}&path=${encodeURIComponent(path)}&name=${encodeURIComponent(name.split('/').pop())}`;

// Les fichiers s'ouvrent dans la même fenêtre ; la flèche de l'en-tête ramène à la vue précédente.
// find : ce que l'on cherchait, pour ouvrir un PDF à la bonne page.
export const openFile = (space, path, name, find, page) => goto(fileUrl(space, path, name) + (find ? `&find=${encodeURIComponent(find)}` : '') + (page ? `&page=${page}` : ''));

// Récents et favoris : sans « starred », le fichier vient d'être ouvert.
export const markOpened = (space, path) => api('PUT', `/spaces/${space}/mark`, { path }).catch(() => {});
export const setStar = (space, path, starred) => api('PUT', `/spaces/${space}/mark`, { path, starred });
