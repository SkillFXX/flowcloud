// Application installable : bouton d'installation et page affichée sans connexion (voir service-worker.js).
import { t } from './i18n.svelte.js';

export const pwa = $state({ prompt: null });

addEventListener('beforeinstallprompt', (e) => {
	e.preventDefault(); // le bouton est dans les préférences
	pwa.prompt = e;
});
addEventListener('appinstalled', () => (pwa.prompt = null));

export async function install() {
	const prompt = pwa.prompt;
	pwa.prompt = null; // ne sert qu'une fois ; le navigateur en redonne un si la personne refuse
	await prompt.prompt();
}

const escape = (s) => s.replace(/[&<>"]/g, (c) => `&#${c.charCodeAt(0)};`);

// Appelé à chaque changement de langue. `caches` n'existe qu'en HTTPS ou sur localhost.
export async function saveOfflinePage(lang) {
	if (!('caches' in window)) return;
	const html = `<!doctype html>
<html lang="${lang}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>FlowCloud</title>
<style>
body{margin:0;min-height:100vh;min-height:100dvh;display:grid;place-content:center;justify-items:center;gap:1.2rem;padding:1.5rem;box-sizing:border-box;text-align:center;font:15px system-ui,sans-serif;background:#262626;color:#f2f2f2}
p{margin:0}button{font:inherit;font-weight:600;padding:.6rem 1.2rem;border:0;border-radius:12px;background:#90caf9;color:#0b1f33;cursor:pointer}
.light{background:#f1f3f6;color:#1b1f27}.light button{background:#1967c4;color:#fff}
</style></head><body><script>
const c=localStorage.getItem('theme');
if(c==='light'||(c!=='dark'&&matchMedia('(prefers-color-scheme: light)').matches))document.body.className='light';
addEventListener('online',()=>location.reload());
</script><p>${escape(t('error.offline'))}</p><button onclick="location.reload()">${escape(t('common.retry'))}</button></body></html>`;
	try {
		const cache = await caches.open('offline');
		await cache.put('/offline', new Response(html, { headers: { 'Content-Type': 'text/html; charset=utf-8' } }));
	} catch {
		// Stockage refusé (navigation privée) : seule la page hors connexion manque.
	}
}
