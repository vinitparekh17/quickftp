<script lang="ts">
  import {
    browseServer,
    connectionMenu,
    editConnection,
    importProfileOf,
    removeConnection,
    testingId,
    testLogin,
  } from '../actions';
  import { formatDateTime } from '../deploymentUtils';
  import { environmentShort, securityLabel } from '../selectionScope';
  import { connections } from '../stores';
  import {
    loadingWorkspace,
    selectConnection,
    selectedConnection,
    selectedConnectionId,
  } from '../workspace';
  import Icon from './Icon.svelte';
  import ListPane from './ListPane.svelte';

  let { collapsed, onexpand }: { collapsed: boolean; onexpand: () => void } =
    $props();

  const day = (iso: string) =>
    new Date(iso).toLocaleDateString([], { day: 'numeric', month: 'short' });
</script>

<ListPane
  pane="connections"
  title="Connections"
  rows={$connections}
  selectedId={$selectedConnectionId}
  describe={(connection) => connection.name}
  onselect={(connection) => selectConnection(connection.id)}
  onopen={(connection) => browseServer(connection.id)}
  onedit={(connection) => editConnection(connection.id)}
  ondelete={removeConnection}
  menu={connectionMenu}
  {collapsed}
  {onexpand}
>
  {#snippet tools()}
    <button
      type="button"
      class="btn btn-small"
      disabled={!$selectedConnection || $testingId !== null}
      onclick={() => $selectedConnection && testLogin($selectedConnection)}
      >Test login</button
    >
    <button
      type="button"
      class="icon-button"
      aria-label="Add connection"
      title="Add connection (Ctrl+Shift+N)"
      onclick={() => editConnection(0)}><Icon name="plus" size={15} /></button
    >
  {/snippet}
  {#snippet row(connection)}
    <span
      class="environment is-{connection.environment || 'unset'}"
      title={connection.environment
        ? undefined
        : 'Environment not set. Edit the connection to set it.'}
      >{environmentShort(connection.environment) || 'NOT SET'}</span
    >
    <span class="ellipsis grow name">{connection.name}</span>
    <span class="ellipsis hint column-host">{connection.host}</span>
    <span
      class={[
        'hint',
        { 'is-warning': connection.protocol !== 'ftps_explicit' },
      ]}
      title={securityLabel(connection)}
      >{connection.protocol === 'ftps_explicit' ? 'FTPS' : 'FTP'}</span
    >
    <span class="column-test">
      {#if $testingId === connection.id}
        <span class="status small"
          ><Icon name="loader" size={12} spin />Testing</span
        >
      {:else if !connection.lastCheckAt}
        <span class="hint">Not tested</span>
      {:else if connection.lastCheckError}
        <span
          class="status small is-danger"
          title="{formatDateTime(
            connection.lastCheckAt
          )}: {connection.lastCheckError}"
          ><Icon name="error" size={12} />Login failed {day(
            connection.lastCheckAt
          )}</span
        >
      {:else}
        <span
          class="status small is-success"
          title="Login worked on {formatDateTime(connection.lastCheckAt)}"
          ><Icon name="success" size={12} />Login OK {day(
            connection.lastCheckAt
          )}</span
        >
      {/if}
    </span>
  {/snippet}
  {#snippet empty()}
    {#if $loadingWorkspace}
      Loading…
    {:else}
      <p>Add the server you want to publish to.</p>
      <button
        type="button"
        class="btn btn-primary"
        onclick={() => editConnection(0)}>Add connection…</button
      >
      <button
        type="button"
        class="btn"
        onclick={() => importProfileOf('connection')}>Import…</button
      >
    {/if}
  {/snippet}
</ListPane>
