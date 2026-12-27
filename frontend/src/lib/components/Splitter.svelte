<script lang="ts">
  interface Props {
    label: string;
    /** The direction in which the divider moves. */
    axis: 'x' | 'y';
    value: number;
    min: number;
    max: number;
    /** How much the value changes when the divider moves by one pixel. */
    perPixel?: number;
    onreset: () => void;
  }
  let {
    label,
    axis,
    value = $bindable(),
    min,
    max,
    perPixel = 1,
    onreset,
  }: Props = $props();

  const clamp = (next: number) => Math.min(max, Math.max(min, next));
  let start: { at: number; value: number } | null = $state(null);
  const at = (event: PointerEvent) =>
    axis === 'x' ? event.clientX : event.clientY;

  function keydown(event: KeyboardEvent) {
    const forward = axis === 'x' ? 'ArrowRight' : 'ArrowDown';
    const back = axis === 'x' ? 'ArrowLeft' : 'ArrowUp';
    if (event.key !== forward && event.key !== back) return;
    event.preventDefault();
    value = clamp(value + (event.key === forward ? 16 : -16) * perPixel);
  }
</script>

<!-- A separator that can be moved is a control, as the ARIA pattern describes. -->
<!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
<div
  class={[`splitter splitter-${axis}`, { dragging: start }]}
  role="separator"
  tabindex="0"
  aria-label={label}
  aria-orientation={axis === 'x' ? 'vertical' : 'horizontal'}
  aria-valuemin={Math.round(min * 100) / 100}
  aria-valuemax={Math.round(max * 100) / 100}
  aria-valuenow={Math.round(value * 100) / 100}
  onkeydown={keydown}
  ondblclick={onreset}
  onpointerdown={(event) => {
    event.currentTarget.setPointerCapture(event.pointerId);
    start = { at: at(event), value: clamp(value) };
  }}
  onpointermove={(event) => {
    if (start) value = clamp(start.value + (at(event) - start.at) * perPixel);
  }}
  onpointerup={() => (start = null)}
  onpointercancel={() => (start = null)}
></div>
