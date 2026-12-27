<script lang="ts">
  import { projects, connections } from '../stores';
  import {
    detailTab,
    loadingWorkspace,
    maximised,
    reviewing,
    selectedConnection,
    selectedRun,
    type DetailTab,
  } from '../workspace';
  import Icon from './Icon.svelte';
  import ReviewPane from './ReviewPane.svelte';
  import RunFiles from './RunFiles.svelte';
  import RunLog from './RunLog.svelte';
  import RunSummary from './RunSummary.svelte';
  import ServerFiles from './ServerFiles.svelte';
  import StatusText from './StatusText.svelte';
  import Tabs from './Tabs.svelte';

  const tabs = [
    { id: 'summary', label: 'Summary' },
    { id: 'files', label: 'Files' },
    { id: 'log', label: 'Log' },
    { id: 'server', label: 'Server files' },
  ];
</script>

<section class="pane" data-pane="detail" aria-label="Detail">
  <header class="pane-header">
    {#if $reviewing}
      <h2>Review deployment</h2>
    {:else}
      <Tabs
        label="Detail"
        {tabs}
        active={$detailTab}
        onselect={(id) => ($detailTab = id as DetailTab)}
        target
      />
      {#if $detailTab === 'server'}
        {#if $selectedConnection}<span class="hint ellipsis pane-title"
            >{$selectedConnection.name}, {$selectedConnection.host}</span
          >{/if}
      {:else if $selectedRun}
        <span class="pane-title"
          ><strong
            >{$selectedRun.id ? `Run #${$selectedRun.id}` : 'New run'}</strong
          ><StatusText run={$selectedRun} /></span
        >
      {/if}
    {/if}
    <button
      type="button"
      class="icon-button push-left"
      aria-label={$maximised ? 'Restore the panes' : 'Maximise detail'}
      aria-pressed={$maximised}
      title="{$maximised ? 'Restore' : 'Maximise'} (Ctrl+Shift+M)"
      onclick={() => ($maximised = !$maximised)}
      ><Icon name={$maximised ? 'minimize' : 'maximize'} size={14} /></button
    >
  </header>
  <div class="pane-body" role={$reviewing ? undefined : 'tabpanel'}>
    {#if $reviewing}
      <ReviewPane />
    {:else if $detailTab === 'server'}
      {#if $selectedConnection}
        {#key `${$selectedConnection.id}:${$selectedConnection.host}:${$selectedConnection.remoteRoot}`}
          <ServerFiles connection={$selectedConnection} />
        {/key}
      {:else}
        <div class="empty">Select a connection to see its files.</div>
      {/if}
    {:else if $selectedRun}
      {#if $detailTab === 'files'}
        <RunFiles run={$selectedRun} />
      {:else if $detailTab === 'log'}
        <RunLog run={$selectedRun} />
      {:else}
        <RunSummary run={$selectedRun} />
      {/if}
    {:else}
      <div class="empty">
        {#if $loadingWorkspace}
          Loading…
        {:else if !$projects.length || !$connections.length}
          <ol class="first-steps">
            <li class={{ done: $projects.length > 0 }}>
              Add a project: the folder on this PC that is built.
            </li>
            <li class={{ done: $connections.length > 0 }}>
              Add a connection: the server it is published to.
            </li>
            <li>Choose "Review deployment…" to check the target and start.</li>
          </ol>
        {:else}
          Select a run in History, or choose "Review deployment…" for a new one.
        {/if}
      </div>
    {/if}
  </div>
</section>
