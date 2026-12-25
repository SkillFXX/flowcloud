<script>
	import { t } from './i18n.svelte.js';
	// État d'un module en un mot. installed : il dépend d'un service à installer, pas de réglages à remplir.
	let { on, state, installed = false } = $props();
	const bad = $derived(on && state && state !== 'ok');
	const label = $derived(!on ? t('state.off') : !bad ? t('state.on') : state === 'down' ? t('state.down') : installed ? t('state.missing') : t('state.unconfigured'));
</script>

<span class={{ badge: true, on: on && !bad, bad }}>{label}</span>
