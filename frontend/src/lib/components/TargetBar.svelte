<script lang="ts">
  import { cancelRun, review } from '../actions';
  import { environmentLabel, securityLabel } from '../selectionScope';
  import { activeDeployment, connections, deployStatus } from '../stores';
  import { reviewing, selectedConnection, selectedProject } from '../workspace';
  import Icon from './Icon.svelte';

  // While a deployment runs, the bar shows its target and not the selection,
  // so that Cancel can never seem to belong to something else.
  const live = $derived($deployStatus === 'running' ? $activeDeployment : null);
  const connection = $derived(
    live
      ? $connections.find((item) => item.id === live.connectionId)
      : $selectedConnection
  );
  const project = $derived(live ? live.projectName : $selectedProject?.name);
  const name = $derived(live ? live.connectionName : connection?.name);
  const host = $derived(live?.connectionHost ?? connection?.host);
  const port = $derived(live?.connectionPort ?? connection?.port);
  const folder = $derived(
    (live ? live.remoteRoot : connection?.remoteRoot) || '/'
  );
  const environment = $derived(connection?.environment || '');
</script>

<header class="target-bar" aria-label="Deployment target">
  <div class="target">
    <div class="target-names">
      {#if live}<span class="status is-info"
          ><Icon name="loader" size={13} spin />Deploying</span
        >{/if}
      <strong class="ellipsis">{project ?? 'No project selected'}</strong>
      <Icon name="chevronRight" size={13} />
      <strong class="ellipsis">{name ?? 'No connection selected'}</strong>
      {#if connection}<span class="environment is-{environment || 'unset'}"
          >{environmentLabel(environment)}</span
        >{/if}
    </div>
    {#if host}
      <div class="target-address">
        <span class="nowrap selectable">{host}:{port}</span>
        <span class="ellipsis selectable" title={folder}>folder {folder}</span>
        {#if connection}<span
            class={[
              'nowrap',
              (connection.protocol !== 'ftps_explicit' ||
                !connection.tlsVerify) &&
                'is-warning',
            ]}>{securityLabel(connection)}</span
          >{/if}
      </div>
    {/if}
  </div>
  {#if live}
    <button type="button" class="btn" onclick={cancelRun}
      ><Icon name="close" size={14} />Cancel deployment</button
    >
  {:else}
    <button
      type="button"
      class="btn btn-primary"
      title="Ctrl+Shift+D"
      disabled={!$selectedProject || !$selectedConnection || $reviewing}
      onclick={() => review()}>Review deployment…</button
    >
  {/if}
</header>
