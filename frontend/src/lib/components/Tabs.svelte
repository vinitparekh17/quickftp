<script lang="ts">
  interface Props {
    label: string;
    tabs: { id: string; label: string; disabled?: boolean }[];
    active: string;
    onselect: (id: string) => void;
    /** The selected tab takes the focus when the pane is chosen with a key. */
    target?: boolean;
  }
  let { label, tabs, active, onselect, target = false }: Props = $props();
  let element: HTMLDivElement;
  // One tab must stay reachable even if none is open.
  const reachable = $derived(
    tabs.some((tab) => tab.id === active && !tab.disabled)
      ? active
      : tabs.find((tab) => !tab.disabled)?.id
  );

  function keydown(event: KeyboardEvent) {
    const step = { ArrowRight: 1, ArrowLeft: -1 }[event.key];
    if (!step) return;
    event.preventDefault();
    const usable = tabs.filter((tab) => !tab.disabled);
    const from = usable.findIndex((tab) => tab.id === reachable);
    const next = usable[(from + step + usable.length) % usable.length];
    onselect(next.id);
    element.querySelector<HTMLElement>(`[data-tab="${next.id}"]`)?.focus();
  }
</script>

<div
  bind:this={element}
  class="tabs"
  role="tablist"
  tabindex="-1"
  aria-label={label}
  onkeydown={keydown}
>
  {#each tabs as tab (tab.id)}
    <button
      type="button"
      role="tab"
      data-tab={tab.id}
      data-focus={target && tab.id === reachable ? '' : undefined}
      tabindex={tab.id === reachable ? 0 : -1}
      aria-selected={tab.id === active}
      disabled={tab.disabled}
      onclick={() => onselect(tab.id)}>{tab.label}</button
    >
  {/each}
</div>
