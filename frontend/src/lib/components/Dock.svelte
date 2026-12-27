<script lang="ts">
  import { activeDeployment, transferSummary } from '../stores';
  import { dockOpen, dockTab, showDock, type DockTab } from '../workspace';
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
</script>

<section class="pane dock" aria-label="Output and transfers">
  <header class="pane-header">
    <Tabs
      label="Output and transfers"
      {tabs}
      active={$dockOpen ? $dockTab : ''}
      onselect={(id) => showDock(id as DockTab)}
    />
    <button
      type="button"
      class="icon-button push-left"
      aria-label={$dockOpen ? 'Hide output' : 'Show output'}
      aria-expanded={$dockOpen}
      title="{$dockOpen ? 'Hide' : 'Show'} (Ctrl+J)"
      onclick={() => ($dockOpen = !$dockOpen)}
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
