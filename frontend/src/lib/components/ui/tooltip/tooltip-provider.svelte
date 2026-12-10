<script lang="ts">
	import { Tooltip as TooltipPrimitive } from 'bits-ui';

	// A tooltip opens on hover or keyboard focus only: a dialog that focuses its first button must not show one.
	let { ignoreNonKeyboardFocus = true, ...restProps }: TooltipPrimitive.ProviderProps = $props();
</script>

<TooltipPrimitive.Provider {ignoreNonKeyboardFocus} {...restProps} />
