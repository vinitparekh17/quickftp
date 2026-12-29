<script lang="ts">
  import {
    connectionMenu,
    editConnection,
    importProfileOf,
    removeConnection,
    testingId,
    useConnection,
  } from '../actions';
  import { formatDateTime } from '../deploymentUtils';
  import { linkedConnections } from '../projectLinks';
  import { environmentShort, securityLabel } from '../selectionScope';
  import { connections } from '../stores';
  import { selectedConnectionId, selectedProject } from '../workspace';
  import Icon from './Icon.svelte';
  import Picker from './Picker.svelte';

  let { onclose }: { onclose: (returnFocus: boolean) => void } = $props();

  const linked = $derived(linkedConnections($selectedProject, $connections));
  const others = $derived($connections.filter((c) => !linked.includes(c)));
  const day = (iso: string) =>
    new Date(iso).toLocaleDateString([], { day: 'numeric', month: 'short' });
</script>

<Picker
  label="Find a connection"
  groups={$selectedProject
    ? [
        { title: `${$selectedProject.name} is published to`, rows: linked },
        {
          title: `Choose one to link it to ${$selectedProject.name}`,
          rows: others,
        },
      ]
    : [{ rows: others }]}
  selectedId={$selectedConnectionId}
  describe={(connection) => `${connection.name}, ${connection.host}`}
  onpick={useConnection}
  onedit={(connection) => editConnection(connection.id)}
  ondelete={removeConnection}
  menu={connectionMenu}
  empty="No connections yet."
  {onclose}
>
  {#snippet row(connection)}
    <span
      class="environment is-{connection.environment || 'unset'}"
      title={connection.environment
        ? undefined
        : 'Environment not set. Edit the connection to set it.'}
      >{environmentShort(connection.environment) || 'NOT SET'}</span
    >
    <span class="picker-name grow">
      <span class="ellipsis">{connection.name}</span>
      <span class="ellipsis hint"
        >{connection.host}<span
          class={{ 'is-warning': connection.protocol !== 'ftps_explicit' }}
          title={securityLabel(connection)}
          >{connection.protocol === 'ftps_explicit' ? ', FTPS' : ', FTP'}</span
        ></span
      >
    </span>
    {#if $testingId === connection.id}
      <span class="status small"
        ><Icon name="loader" size={13} spin />Testing</span
      >
    {:else if !connection.lastCheckAt}
      <span class="hint">Not tested</span>
    {:else if connection.lastCheckError}
      <span
        class="status small is-danger"
        title="{formatDateTime(
          connection.lastCheckAt
        )}: {connection.lastCheckError}"
        ><Icon name="error" size={13} />Login failed {day(
          connection.lastCheckAt
        )}</span
      >
    {:else}
      <span
        class="status small is-success"
        title="Login worked on {formatDateTime(connection.lastCheckAt)}"
        ><Icon name="success" size={13} />Login OK {day(
          connection.lastCheckAt
        )}</span
      >
    {/if}
  {/snippet}
  {#snippet footer()}
    <button
      type="button"
      class="btn btn-quiet"
      title="Ctrl+Shift+N"
      onclick={() => {
        onclose(true);
        editConnection(0);
      }}><Icon name="plus" size={14} />Add connection…</button
    >
    <button
      type="button"
      class="btn btn-quiet"
      onclick={() => {
        onclose(true);
        void importProfileOf('connection');
      }}>Import…</button
    >
  {/snippet}
</Picker>
