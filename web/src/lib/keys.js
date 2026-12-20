// Les raccourcis clavier ne doivent pas agir quand on écrit dans un champ ou qu'une fenêtre est ouverte.
export function busy(event) {
	const t = event.target;
	return !!(t?.closest?.('input, textarea, select, [contenteditable="true"]') || document.querySelector('dialog[open]'));
}

// Ctrl sous Linux et Windows, Cmd sous macOS.
export const primary = (event) => (event.ctrlKey || event.metaKey) && !event.altKey && !event.shiftKey;
