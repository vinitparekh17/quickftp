<script lang="ts">
  import { DEPLOYMENT_STAGES } from '../deploymentUtils';
  import { press } from '../press';
  import {
    activeDeployment,
    deployPhase,
    deployStatus,
    pendingDeployments,
    rollingBackId,
    transferSummary,
  } from '../stores';
  import {
    dockOpen,
    dockTab,
    showDock,
    showLiveRun,
    type DockTab,
  } from '../workspace';
  import AppLogPanel from './AppLogPanel.svelte';
  import Icon from './Icon.svelte';
  import RunLog from './RunLog.svelte';
  import Tabs from './Tabs.svelte';
  import TransfersPanel from './TransfersPanel.svelte';

  const tabs = $derived([
    { id: 'output', label: 'Output' },
    {
      id: 'transfers',
      label: $transferSummary.active
        ? `Transfers (${$transferSummary.active} active)`
        : $transferSummary.attention
          ? `Transfers (${$transferSummary.attention} need attention)`
          : 'Transfers',
    },
    { id: 'log', label: 'Application log' },
  ]);
  const phase = $derived(
    DEPLOYMENT_STAGES.find((stage) => stage.key === $deployPhase)?.label ??
      'Starting'
  );
</script>

<section
  class={['pane dock', { open: $dockOpen }]}
  aria-label="Output and transfers"
>
  <header class="pane-header">
    <Tabs
      label="Output and transfers"
      {tabs}
      active={$dockOpen ? $dockTab : ''}
      onselect={(id) => showDock(id as DockTab)}
    />
    <span class="dock-status push-left" role="status">
      {#if $deployStatus === 'running'}
        <button type="button" class="link ellipsis" onclick={showLiveRun}
          >{$activeDeployment?.projectName} to {$activeDeployment?.connectionName}:
          {phase}</button
        >
      {:else if $rollingBackId !== null}
        <Icon name="loader" size={13} spin />Rolling back run #{$rollingBackId}
      {:else if $pendingDeployments.length}
        <span class="status is-danger"
          ><Icon name="warning" size={13} />{$pendingDeployments.length} interrupted</span
        >
      {/if}
    </span>
    <button
      type="button"
      class="icon-button"
      aria-label={$dockOpen ? 'Hide output' : 'Show output'}
      aria-expanded={$dockOpen}
      title="{$dockOpen ? 'Hide' : 'Show'} (Ctrl+J)"
      {...press(() => ($dockOpen = !$dockOpen))}
      ><Icon name={$dockOpen ? 'chevronDown' : 'chevronUp'} size={15} /></button
    >
  </header>
  {#if $dockOpen}
    <div class="pane-body" role="tabpanel">
      {#if $dockTab === 'transfers'}
        <TransfersPanel />
      {:else if $dockTab === 'log'}
        <AppLogPanel />
      {:else if $activeDeployment}
        <RunLog run={$activeDeployment} />
      {:else}
        <div class="empty">
          The output of a deployment appears here. Earlier runs keep their log
          under History.
        </div>
      {/if}
    </div>
  {/if}
</section>
