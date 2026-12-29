<script lang="ts">
  import appIcon from '../../assets/quickftp-icon.png';
  import Dialog from './Dialog.svelte';

  let { shortcuts, onclose }: { shortcuts: boolean; onclose: () => void } =
    $props();

  const KEYS = [
    ['Ctrl+1', 'Choose a project'],
    ['Ctrl+2', 'Choose where it is published'],
    ['Ctrl+3, Ctrl+4', 'Go to History or Detail'],
    ['F6, Shift+F6', 'Next or previous pane'],
    ['Arrow keys, Home, End', 'Move through a list'],
    ['Enter', 'Open the selected item'],
    ['F2', 'Edit the marked project or connection'],
    ['Del', 'Delete the marked item, after a question'],
    ['Shift+F10', 'Open the menu of the selected item'],
    ['Ctrl+F', 'Find in the current pane'],
    ['F5', 'Refresh'],
    ['Ctrl+N, Ctrl+Shift+N', 'Add a project or a connection'],
    ['Ctrl+B', 'Browse the files on the server'],
    ['Ctrl+Shift+D', 'Review a deployment. This never starts it'],
    ['Ctrl+J', 'Show or hide output and transfers'],
    ['Ctrl+Shift+H', 'Show or hide the history'],
    ['Ctrl+,', 'Options'],
  ];
</script>

<Dialog
  title={shortcuts ? 'Keyboard shortcuts' : 'About QuickFTP'}
  width={shortcuts ? 520 : 400}
  {onclose}
>
  {#if shortcuts}
    <table class="grid">
      <tbody>
        {#each KEYS as [keys, meaning]}
          <tr><td class="nowrap"><kbd>{keys}</kbd></td><td>{meaning}</td></tr>
        {/each}
      </tbody>
    </table>
    <p class="hint">
      Dividers between panes can be moved with the arrow keys. Double-click a
      divider to reset it, or drag it to the edge to hide the pane.
    </p>
  {:else}
    <div class="about">
      <img src={appIcon} alt="" width="40" height="40" />
      <div>
        <strong>QuickFTP 0.1.0</strong>
        <p>Publishes Angular and .NET builds to FTP and FTPS servers.</p>
      </div>
    </div>
  {/if}
  {#snippet footer()}
    <button
      type="button"
      class="btn btn-primary"
      data-autofocus
      onclick={onclose}>Close</button
    >
  {/snippet}
</Dialog>
