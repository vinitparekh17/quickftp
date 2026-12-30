<script lang="ts">
  import { untrack } from 'svelte';
  import { press } from '../press';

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
  // The line under the open tab glides to the next one.
  let line = $state({ x: 0, width: 0 });
  $effect(() => {
    void tabs;
    const tab = element.querySelector<HTMLElement>(`[data-tab="${active}"]`);
    const from = untrack(() => line.x);
    line = { x: tab?.offsetLeft ?? from, width: tab?.offsetWidth ?? 0 };
  });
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
      {...press(() => onselect(tab.id))}>{tab.label}</button
    >
  {/each}
  <span
    class="tab-line"
    style:transform="translateX({line.x}px) scaleX({line.width})"
  ></span>
</div>
