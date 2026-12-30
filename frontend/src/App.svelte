<script lang="ts">
  import { onMount } from 'svelte';
  import { flip } from 'svelte/animate';
  import AboutDialog from './lib/components/AboutDialog.svelte';
  import ConfirmDialog from './lib/components/ConfirmDialog.svelte';
  import ConnectionForm from './lib/components/ConnectionForm.svelte';
  import ContextMenu from './lib/components/ContextMenu.svelte';
  import Icon from './lib/components/Icon.svelte';
  import OptionsDialog from './lib/components/OptionsDialog.svelte';
  import ProjectForm from './lib/components/ProjectForm.svelte';
  import Workspace from './lib/components/Workspace.svelte';
  import { fade } from './lib/motion';
  import { handleKey, runCommand } from './lib/commands';
  import { connectEvents } from './lib/events';
  import { environmentLabel } from './lib/selectionScope';
  import { connections, projects, toasts } from './lib/stores';
  import { onEvent, setWindowTitle } from './lib/wailsjs';
  import {
    loadWorkspace,
    openDialog,
    selectedConnection,
    selectedProject,
  } from './lib/workspace';

  onMount(() => {
    const stops = [connectEvents(), onEvent('menu:command', runCommand)];
    void loadWorkspace();
    return () => stops.forEach((stop) => stop());
  });

  const title = $derived(
    [
      'QuickFTP',
      $selectedProject &&
        $selectedConnection &&
        `${$selectedProject.name} › ${$selectedConnection.name}`,
      $selectedConnection && environmentLabel($selectedConnection.environment),
    ]
      .filter(Boolean)
      .join(' - ')
  );
  $effect(() => setWindowTitle(title));

  const edited = $derived.by(() => {
    const dialog = $openDialog;
    const find = <T extends { id: number }>(items: T[]) =>
      items.find((item) => dialog && 'id' in dialog && item.id === dialog.id) ??
      null;
    return { project: find($projects), connection: find($connections) };
  });
  const close = () => ($openDialog = null);
</script>

<svelte:window onkeydown={handleKey} />

<Workspace />
<ContextMenu />

<!-- Each opening is a new dialog, also while the last one still fades. -->
{#if $openDialog}
  {#key $openDialog}
    {#if $openDialog.kind === 'project'}
      <ProjectForm project={edited.project} onclose={close} />
    {:else if $openDialog.kind === 'connection'}
      <ConnectionForm connection={edited.connection} onclose={close} />
    {:else if $openDialog.kind === 'options'}
      <OptionsDialog onclose={close} />
    {:else}
      <AboutDialog
        shortcuts={$openDialog.kind === 'shortcuts'}
        onclose={close}
      />
    {/if}
  {/key}
{/if}
<ConfirmDialog />

<div class="toasts" role="status">
  {#each $toasts as t (t.id)}
    <div
      class="toast toast-{t.type}"
      out:fade={{ move: 6 }}
      animate:flip={{ duration: 160 }}
    >
      <Icon name={t.type} size={16} /><span>{t.message}</span>
    </div>
  {/each}
</div>
