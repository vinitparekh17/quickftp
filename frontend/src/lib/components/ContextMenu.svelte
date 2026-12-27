<script lang="ts" module>
  import { contextMenu as store, type MenuItem } from '../workspace';

  /** Opens a menu at the mouse, or below the element if a key opened it. */
  export function openMenu(event: Event, label: string, items: MenuItem[]) {
    event.preventDefault();
    event.stopPropagation();
    const mouse = event as MouseEvent;
    const atMouse = event.type === 'contextmenu' && mouse.button === 2;
    const box = (event.currentTarget as HTMLElement).getBoundingClientRect();
    store.set({
      x: atMouse ? mouse.clientX : box.left,
      y: atMouse ? mouse.clientY : Math.min(box.bottom, window.innerHeight),
      label,
      items,
    });
  }
</script>

<script lang="ts">
  import { tick } from 'svelte';
  import { contextMenu } from '../workspace';

  let element: HTMLDivElement | undefined = $state();
  let position = $state({ x: 0, y: 0 });
  let opener: HTMLElement | null = null;

  $effect(() => {
    const menu = $contextMenu;
    if (!menu) return;
    opener = document.activeElement as HTMLElement | null;
    position = { x: menu.x, y: menu.y };
    void tick().then(() => {
      if (!element) return;
      position = {
        x: Math.max(4, Math.min(menu.x, innerWidth - element.offsetWidth - 4)),
        y: Math.max(
          4,
          Math.min(menu.y, innerHeight - element.offsetHeight - 4)
        ),
      };
      element.querySelector<HTMLElement>('button:not(:disabled)')?.focus();
    });
  });

  function close(returnFocus = true) {
    contextMenu.set(null);
    if (returnFocus) opener?.focus();
  }

  function keydown(event: KeyboardEvent) {
    event.stopPropagation();
    if (event.key === 'Escape' || event.key === 'Tab') {
      event.preventDefault();
      return close();
    }
    const step = { ArrowDown: 1, ArrowUp: -1, Home: 0, End: 0 }[event.key];
    if (step === undefined) return;
    event.preventDefault();
    const items = [
      ...element!.querySelectorAll<HTMLButtonElement>('button:not(:disabled)'),
    ];
    const index = items.indexOf(document.activeElement as HTMLButtonElement);
    const next =
      event.key === 'Home'
        ? 0
        : event.key === 'End'
          ? items.length - 1
          : (index + step + items.length) % items.length;
    items[next]?.focus();
  }
</script>

<svelte:window
  onpointerdown={(event) => {
    if ($contextMenu && !element?.contains(event.target as Node)) close(false);
  }}
  onresize={() => $contextMenu && close()}
  onblur={() => $contextMenu && close(false)}
/>

{#if $contextMenu}
  <div
    bind:this={element}
    class="context-menu"
    role="menu"
    tabindex="-1"
    aria-label={$contextMenu.label}
    style:left="{position.x}px"
    style:top="{position.y}px"
    onkeydown={keydown}
  >
    {#each $contextMenu.items as item}
      {#if item.separated}<hr />{/if}
      <button
        type="button"
        role="menuitem"
        class={{ danger: item.danger }}
        disabled={item.disabled}
        onclick={() => {
          close();
          item.run();
        }}
        ><span>{item.label}</span>{#if item.shortcut}<kbd>{item.shortcut}</kbd
          >{/if}</button
      >
    {/each}
  </div>
{/if}
