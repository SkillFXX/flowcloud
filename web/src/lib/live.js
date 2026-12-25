// Liaison avec les autres personnes qui ont ouvert le même dessin (internal/api/live.go). Sans elle
// (proxy qui bloque les WebSockets, coupure), on continue seul et on réessaie.
export function connect(space, path, on) {
	const url = `${location.origin.replace(/^http/, 'ws')}/api/spaces/${space}/draw?path=${encodeURIComponent(path)}`;
	let socket;
	let closed = false;
	let delay = 1000;
	let timer;
	let joined = false; // déjà connecté une fois : au retour, on renvoie ce qu'on a fait entre-temps

	const send = (message) => socket?.readyState === WebSocket.OPEN && (socket.send(JSON.stringify(message)), true);
	const away = () => send({ type: 'away', away: document.visibilityState === 'hidden' });

	function open() {
		socket = new WebSocket(url);
		socket.onmessage = ({ data }) => {
			const m = JSON.parse(data);
			if (m.type === 'welcome') {
				delay = 1000;
				away();
				on.welcome(m.id, joined);
				joined = true;
			} else on[m.type]?.(m);
		};
		socket.onclose = () => {
			if (closed) return;
			on.lost();
			timer = setTimeout(open, delay);
			delay = Math.min(delay * 2, 60000);
		};
	}
	open();
	document.addEventListener('visibilitychange', away);
	return {
		send,
		close() {
			closed = true;
			clearTimeout(timer);
			document.removeEventListener('visibilitychange', away);
			socket.close();
		}
	};
}
