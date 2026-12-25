<script>
	import { t } from './i18n.svelte.js';
	// État d'un module en un mot. Un service absent est un choix, pas une panne.
	let { on, state } = $props();
	const bad = $derived(on && state && state !== 'ok' && state !== 'missing');
	const label = $derived(state === 'missing' ? t('state.missing') : !on ? t('state.off') : !bad ? t('state.on') : state === 'down' ? t('state.down') : t('state.unconfigured'));
</script>

<span class={{ badge: true, on: on && !bad && state !== 'missing', bad }}>{label}</span>
