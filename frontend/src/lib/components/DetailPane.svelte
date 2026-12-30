<script lang="ts">
  import { choose, editConnection, editProject, importAll } from '../actions';
  import { press } from '../press';
  import { projects, connections } from '../stores';
  import {
    detailTab,
    historyOpen,
    loadingWorkspace,
    reviewing,
    selectedConnection,
    selectedProject,
    selectedProjectId,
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
  {#if $projects.length || $connections.length || ($loadingWorkspace && $selectedProjectId !== null)}
    <header class="pane-header">
      {#if $selectedProject}
        <button
          type="button"
          class="icon-button"
          aria-label={$historyOpen ? 'Hide history' : 'Show history'}
          aria-pressed={$historyOpen}
          title="{$historyOpen ? 'Hide' : 'Show'} history (Ctrl+Shift+H)"
          {...press(() => ($historyOpen = !$historyOpen))}
          ><Icon name="panel" size={15} /></button
        >
      {/if}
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
          {#if $selectedConnection}<span
              class="hint ellipsis pane-title push-left"
              >{$selectedConnection.name}, {$selectedConnection.host}</span
            >{/if}
        {:else if $selectedRun}
          <span class="pane-title push-left"
            ><strong
              >{$selectedRun.id ? `Run #${$selectedRun.id}` : 'New run'}</strong
            ><StatusText run={$selectedRun} /></span
          >
        {/if}
      {/if}
    </header>
  {/if}
  <div class="pane-body" role={$reviewing ? undefined : 'tabpanel'}>
    {#if $reviewing}
      <ReviewPane />
    {:else if $detailTab === 'server'}
      {#if $selectedConnection}
        {#key `${$selectedConnection.id}:${$selectedConnection.host}:${$selectedConnection.remoteRoot}`}
          <ServerFiles connection={$selectedConnection} />
        {/key}
      {:else}
        <div class="empty">
          <p>Choose a connection to see its files.</p>
          <button
            type="button"
            class="btn"
            {...press(() => choose('connection'))}>Choose a connection…</button
          >
        </div>
      {/if}
    {:else if $selectedRun}
      {#if $detailTab === 'files'}
        <RunFiles run={$selectedRun} />
      {:else if $detailTab === 'log'}
        <RunLog run={$selectedRun} />
      {:else}
        <RunSummary run={$selectedRun} />
      {/if}
    {:else if $loadingWorkspace}
      <div class="empty late">Loading…</div>
    {:else if !$projects.length || !$connections.length}
      <div class="empty">
        <ol class="first-steps">
          <li class={{ done: $projects.length > 0 }}>
            <span
              ><strong>Add a project</strong>The folder on this PC that is
              built.</span
            >{#if $projects.length}<Icon
                name="check"
                size={16}
                title="Done"
              />{:else}<button
                type="button"
                class="btn btn-primary"
                onclick={() => editProject(0)}>Add project…</button
              >{/if}
          </li>
          <li class={{ done: $connections.length > 0 }}>
            <span
              ><strong>Add a connection</strong>The server it is published to.</span
            >{#if $connections.length}<Icon
                name="check"
                size={16}
                title="Done"
              />{:else}<button
                type="button"
                class={['btn', { 'btn-primary': $projects.length }]}
                onclick={() => editConnection(0)}>Add connection…</button
              >{/if}
          </li>
          <li>
            <span
              ><strong>Review and deploy</strong>You see every file that will
              change before anything is sent.</span
            >
          </li>
        </ol>
        <p>
          <button type="button" class="link" onclick={importAll}
            >Or import data from another PC…</button
          >
        </p>
      </div>
    {:else if !$selectedConnection}
      <div class="empty">
        <p>
          {$selectedProject?.name ?? 'This project'} has no connection yet. Choose
          the server it is published to.
        </p>
        <button
          type="button"
          class="btn btn-primary"
          {...press(() => choose('connection'))}>Choose a connection…</button
        >
      </div>
    {:else}
      <div class="empty">
        <p>
          Nothing selected. Choose a run in History, or review a new deployment.
        </p>
      </div>
    {/if}
  </div>
</section>
