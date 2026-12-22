// Envois en cours, communs aux fichiers et aux photos : le suivi reste affiché d'une vue à l'autre.
import { upload } from './api.js';

export const transfers = $state({ list: [] });

// items : { file, directory }. onSent est appelé après chaque fichier, réussi ou non.
export async function sendFiles(space, items, onSent) {
	const start = transfers.list.length;
	for (const { file } of items) transfers.list.push({ name: file.name, size: file.size, sent: 0, error: '', done: false, duplicate: false });
	const added = transfers.list.slice(start);
	for (const [i, { file, directory, replace }] of items.entries()) {
		const t = added[i];
		try {
			({ duplicate: t.duplicate } = await upload(space, directory, file, (n) => (t.sent = n), replace));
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
	transfers.list.push({ name, size: 0, sent: 0, error: '', done: false, duplicate: false, task: true });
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
