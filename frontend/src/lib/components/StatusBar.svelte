<script lang="ts">
  import { DEPLOYMENT_STAGES } from '../deploymentUtils';
  import {
    activeDeployment,
    deployPhase,
    deployStatus,
    pendingDeployments,
    rollingBackId,
    transferSummary,
  } from '../stores';
  import { showDock, showLiveRun } from '../workspace';
  import Icon from './Icon.svelte';

  const count = (n: number) => `${n} ${n === 1 ? 'transfer' : 'transfers'}`;
  const phase = $derived(
    DEPLOYMENT_STAGES.find((stage) => stage.key === $deployPhase)?.label ??
      'Starting'
  );
</script>

<footer class="status-bar">
  <span role="status">
    {#if $deployStatus === 'running'}
      <button type="button" class="link" onclick={showLiveRun}
        ><Icon name="loader" size={12} spin />Deploying {$activeDeployment?.projectName}
        to {$activeDeployment?.connectionName}: {phase}</button
      >
    {:else if $rollingBackId !== null}
      <Icon name="loader" size={12} spin />Rolling back run #{$rollingBackId}
    {:else}
      No deployment running
    {/if}
  </span>
  <button type="button" class="link" onclick={() => showDock('transfers')}
    >{$transferSummary.active
      ? `${count($transferSummary.active)} active`
      : 'No active transfers'}</button
  >
  {#if $transferSummary.attention}
    <button
      type="button"
      class="link is-danger"
      onclick={() => showDock('transfers')}
      ><Icon name="warning" size={12} />{count($transferSummary.attention)}
      {$transferSummary.attention === 1 ? 'needs' : 'need'}
      attention</button
    >
  {/if}
  {#if $pendingDeployments.length}
    <span class="is-danger"
      ><Icon name="warning" size={12} />{$pendingDeployments.length} interrupted</span
    >
  {/if}
  <span class="push-left">History: this PC only</span>
</footer>
