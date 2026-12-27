<script lang="ts">
  import { deployStatus } from '../stores';
  import {
    DEFAULT_LAYOUT,
    dockOpen,
    layout,
    maximised,
    reviewing,
  } from '../workspace';
  import ConnectionsPane from './ConnectionsPane.svelte';
  import DetailPane from './DetailPane.svelte';
  import Dock from './Dock.svelte';
  import HistoryPane from './HistoryPane.svelte';
  import ProjectsPane from './ProjectsPane.svelte';
  import RecoveryBar from './RecoveryBar.svelte';
  import Splitter from './Splitter.svelte';
  import StatusBar from './StatusBar.svelte';
  import TargetBar from './TargetBar.svelte';

  let width = $state(900);
  let height = $state(600); // of the area below the target bar

  const HEADER = 29;
  const MAIN_MIN = 170;
  const TOP_MIN = 84;
  const DOCK_MIN = 110;

  // In a small window the detail pane needs the room during a review or a run.
  const working = $derived($reviewing || $deployStatus === 'running');
  let kept = $state(false);
  $effect(() => {
    if (!working) kept = false;
  });
  const collapsed = $derived(working && height < 640 && !kept);

  const clamp = (value: number, min: number, max: number) =>
    Math.max(min, Math.min(max, value));
  const dockMax = $derived(
    Math.max(DOCK_MIN, height - MAIN_MIN - ($maximised ? 0 : TOP_MIN))
  );
  const dock = $derived(
    $dockOpen ? clamp($layout.dock, DOCK_MIN, dockMax) : HEADER
  );
  const topMax = $derived(Math.max(TOP_MIN, height - MAIN_MIN - dock));
  const top = $derived(
    collapsed ? HEADER : clamp($layout.top, TOP_MIN, topMax)
  );
</script>

<div class="workspace">
  <TargetBar />
  <RecoveryBar />
  <main
    class="panes"
    bind:clientWidth={width}
    bind:clientHeight={height}
    aria-label="Workspace"
  >
    {#if !$maximised}
      <div class="pane-row" style:height="{top}px">
        <div class="pane-slot" style:width="{$layout.topSplit * 100}%">
          <ProjectsPane {collapsed} onexpand={() => (kept = true)} />
        </div>
        <Splitter
          label="Width of Projects"
          axis="x"
          bind:value={$layout.topSplit}
          min={0.3}
          max={0.7}
          perPixel={1 / width}
          onreset={() => ($layout.topSplit = DEFAULT_LAYOUT.topSplit)}
        />
        <div class="pane-slot rest">
          <ConnectionsPane {collapsed} onexpand={() => (kept = true)} />
        </div>
      </div>
      {#if !collapsed}
        <Splitter
          label="Height of Projects and Connections"
          axis="y"
          bind:value={$layout.top}
          min={TOP_MIN}
          max={topMax}
          onreset={() => ($layout.top = DEFAULT_LAYOUT.top)}
        />
      {/if}
    {/if}
    <div class="pane-row main-row">
      {#if !$maximised}
        <div class="pane-slot" style:width="{$layout.mainSplit * 100}%">
          <HistoryPane />
        </div>
        <Splitter
          label="Width of History"
          axis="x"
          bind:value={$layout.mainSplit}
          min={0.25}
          max={0.6}
          perPixel={1 / width}
          onreset={() => ($layout.mainSplit = DEFAULT_LAYOUT.mainSplit)}
        />
      {/if}
      <div class="pane-slot rest"><DetailPane /></div>
    </div>
    {#if $dockOpen}
      <Splitter
        label="Height of output and transfers"
        axis="y"
        bind:value={$layout.dock}
        min={DOCK_MIN}
        max={dockMax}
        perPixel={-1}
        onreset={() => ($layout.dock = DEFAULT_LAYOUT.dock)}
      />
    {/if}
    <div style:height="{dock}px" class="dock-slot"><Dock /></div>
  </main>
  <StatusBar />
</div>
