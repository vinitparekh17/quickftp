<script lang="ts">
  import { onMount, type Snippet } from 'svelte';
  import { still } from '../motion';
  import Icon from './Icon.svelte';

  interface Props {
    title: string;
    onclose: () => void;
    busy?: boolean;
    width?: number;
    children: Snippet;
    footer?: Snippet;
  }
  let {
    title,
    onclose,
    busy = false,
    width = 560,
    children,
    footer,
  }: Props = $props();

  let element: HTMLDialogElement;
  const id = $props.id();

  // showModal keeps the focus inside and gives it back when the dialog closes.
  onMount(() => {
    element.showModal();
    element.querySelector<HTMLElement>('[data-autofocus]')?.focus();
    return () => element.close();
  });

  // Closes at once, so that the next key already reaches the window. Only the
  // picture stays while global.css fades it.
  function leave(node: HTMLDialogElement) {
    node.close();
    return { duration: still.matches ? 0 : 130 };
  }
</script>

<dialog
  bind:this={element}
  class="dialog"
  style:width="{width}px"
  aria-labelledby={id}
  out:leave|global
  oncancel={(event) => {
    event.preventDefault();
    if (!busy) onclose();
  }}
>
  <header class="dialog-header">
    <h2 {id}>{title}</h2>
    <button
      type="button"
      class="icon-button"
      aria-label="Close"
      title="Close"
      disabled={busy}
      onclick={onclose}><Icon name="close" size={15} /></button
    >
  </header>
  <div class="dialog-body">{@render children()}</div>
  {#if footer}<footer class="dialog-footer">{@render footer()}</footer>{/if}
</dialog>
