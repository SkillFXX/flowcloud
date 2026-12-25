// Envois en cours : le suivi reste affiché d'une vue à l'autre.
import { upload } from './api.js';

export const transfers = $state({ list: [], small: false });

const recent = 10_000; // le débit se mesure sur les dix dernières secondes
const sum = (list, f) => list.reduce((n, t) => n + f(t), 0);

// Secondes restantes pour les envois, ou null tant qu'on ne peut pas le dire. points : mesures précédentes.
export function timeLeft(points, now = Date.now()) {
	const files = transfers.list.filter((t) => !t.task);
	points.push({ at: now, sent: sum(files, (t) => (t.done ? t.size : t.sent)) });
	while (points.length > 2 && now - points[1].at >= recent) points.shift();
	const [first, last] = [points[0], points.at(-1)];
	const elapsed = (last.at - first.at) / 1000;
	const rest = sum(files, (t) => (t.done || t.error ? 0 : t.size - t.sent));
	const speed = (last.sent - first.sent) / elapsed;
	return elapsed >= 2 && speed > 0 && rest > 0 ? rest / speed : null;
}

// items : { file, directory }. onSent est appelé après chaque fichier, réussi ou non.
export async function sendFiles(space, items, onSent) {
	const start = transfers.list.length;
	for (const { file } of items) transfers.list.push({ name: file.name, size: file.size, sent: 0, error: '', done: false });
	const added = transfers.list.slice(start);
	for (const [i, { file, directory, replace }] of items.entries()) {
		const t = added[i];
		try {
			await upload(space, directory, file, (n) => (t.sent = n), replace);
			t.done = true;
		} catch (e) {
			t.error = e.message;
		}
		await onSent?.();
	}
}

// Une opération du serveur sans progression mesurable (extraction d'une archive) : elle prend place
// dans la même liste que les envois. Renvoie ce que renvoie l'opération.
export async function runTask(name, action) {
	transfers.list.push({ name, size: 0, sent: 0, error: '', done: false, task: true });
	const t = transfers.list[transfers.list.length - 1];
	try {
		const out = await action();
		t.done = true;
		return out;
	} catch (e) {
		t.error = e.message;
		throw e;
	}
}
