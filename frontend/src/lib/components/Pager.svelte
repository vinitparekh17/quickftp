<script lang="ts">
  let {
    page = $bindable(),
    total,
    size = 50,
  }: { page: number; total: number; size?: number } = $props();
  const pages = $derived(Math.max(1, Math.ceil(total / size)));
</script>

{#if total > size}
  <nav class="pager" aria-label="Pages">
    <span
      >{(page * size + 1).toLocaleString()} to {Math.min(
        total,
        (page + 1) * size
      ).toLocaleString()} of {total.toLocaleString()}</span
    >
    <button
      type="button"
      class="btn btn-small"
      disabled={page === 0}
      onclick={() => page--}>Previous</button
    >
    <button
      type="button"
      class="btn btn-small"
      disabled={page + 1 >= pages}
      onclick={() => page++}>Next</button
    >
  </nav>
{/if}
