<script lang="ts">
  import {
    DEFAULT_LAYOUT,
    dockOpen,
    historyOpen,
    historyRuns,
    layout,
    loadingWorkspace,
    selectedProject,
    selectedProjectId,
  } from '../workspace';
  import DetailPane from './DetailPane.svelte';
  import Dock from './Dock.svelte';
  import HistoryPane from './HistoryPane.svelte';
  import RecoveryBar from './RecoveryBar.svelte';
  import Splitter from './Splitter.svelte';
  import TargetBar from './TargetBar.svelte';

  let width = $state(900);
  let height = $state(600); // of the area below the target bar

  const HEADER = 34;
  const MAIN_MIN = 220; // with the gaps around it
  const DOCK_MIN = 120;
  const HISTORY_MIN = 230;

  const dockMax = $derived(Math.max(DOCK_MIN, height - MAIN_MIN));
  const dock = $derived(
    $dockOpen ? Math.max(DOCK_MIN, Math.min(dockMax, $layout.dock)) : HEADER
  );
  const historyMax = $derived(Math.max(HISTORY_MIN, width * 0.55));
  const history = $derived(
    Math.max(HISTORY_MIN, Math.min(historyMax, $layout.history))
  );
  // Without a project there is no history, only the first steps. While QuickFTP
  // starts, a remembered project already gets the space, so that nothing jumps.
  const showHistory = $derived(
    $historyOpen &&
      ($selectedProject !== null ||
        $historyRuns.length > 0 ||
        ($loadingWorkspace && $selectedProjectId !== null))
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
    <div class="main-row">
      {#if showHistory}
        <div class="pane-slot" style:width="{history}px">
          <HistoryPane />
        </div>
        <Splitter
          label="Width of History"
          axis="x"
          bind:value={$layout.history}
          min={HISTORY_MIN}
          max={historyMax}
          onreset={() => ($layout.history = DEFAULT_LAYOUT.history)}
          onhide={() => ($historyOpen = false)}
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
        onhide={() => ($dockOpen = false)}
      />
    {/if}
    <div style:height="{dock}px" class="dock-slot"><Dock /></div>
  </main>
</div>
