// Rend FlowCloud installable. Rien n'est gardé des fichiers ni de l'interface : sans connexion, une page le dit
// (écrite par pwa.svelte.js, dans la langue de la personne).
self.addEventListener('install', () => self.skipWaiting());
self.addEventListener('activate', (e) => e.waitUntil(self.clients.claim()));
self.addEventListener('fetch', (e) => {
	const { pathname } = new URL(e.request.url);
	// Les fichiers ouverts ou téléchargés passent directement par le navigateur.
	if (e.request.mode !== 'navigate' || e.request.method !== 'GET' || /^\/(api|dav)(\/|$)/.test(pathname)) return;
	e.respondWith(fetch(e.request).catch(async () => (await caches.match('/offline')) ?? Response.error()));
});
