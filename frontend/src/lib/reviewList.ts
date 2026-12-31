import type { CommitDTO, DeploymentDTO, ReviewFileDTO } from './types';

export type Outcome = 'deleted' | 'replaced' | 'new' | 'kept';

/** In this order, because what is lost matters most. */
export const OUTCOMES: Outcome[] = ['deleted', 'replaced', 'new', 'kept'];

/** The backend decides what can be deleted; this only applies the choice. */
export function outcomeOf(file: ReviewFileDTO, deleteExtra: boolean): Outcome {
  if (file.change !== 'extra') return file.change;
  return deleteExtra && file.deletable ? 'deleted' : 'kept';
}

export function groupFiles(files: ReviewFileDTO[], deleteExtra: boolean) {
  const groups: Record<Outcome, ReviewFileDTO[]> = {
    deleted: [],
    replaced: [],
    new: [],
    kept: [],
  };
  for (const file of files) groups[outcomeOf(file, deleteExtra)].push(file);
  return groups;
}

export function keptReason(file: ReviewFileDTO): string {
  return {
    '': 'not in the build',
    keep: 'protected by a rule',
    excluded: 'never published',
    same_name: 'same name as a new file, in other letters',
  }[file.protected];
}

export function commitText(commit: CommitDTO): string {
  const place = commit.branch ? ` on ${commit.branch}` : '';
  return `${commit.hash.slice(0, 7)}${place}, ${commit.dirty ? 'plus uncommitted changes' : 'clean'}`;
}

export function approvedText(
  files: NonNullable<DeploymentDTO['reviewed']>
): string {
  return `${files.new} new, ${files.replaced} replaced, ${files.deleted} deleted, ${files.kept} kept`;
}

/** What the backup contains and what it leaves out. */
export function backupText(
  files: ReviewFileDTO[],
  mode: 'all' | 'without_excluded',
  bytes: (n: number) => string
): string {
  const onServer = files.filter((file) => file.change !== 'new');
  const excluded = onServer.filter((file) => file.protected === 'excluded');
  const size = (list: ReviewFileDTO[]) =>
    `${list.length} ${list.length === 1 ? 'file' : 'files'}, ${bytes(list.reduce((sum, file) => sum + file.serverSize, 0))}`;
  if (!onServer.length) return 'The server folder is empty.';
  if (!excluded.length)
    return `Backs up all server files (${size(onServer)}). None of them is on the list of files this project never publishes.`;
  if (mode === 'all')
    return `Backs up all server files (${size(onServer)}). Files this project never publishes are still not published.`;
  return `Backs up ${size(onServer.filter((file) => file.protected !== 'excluded'))}. Not backed up: ${size(excluded)} that this project never publishes. The deployment does not change them, so it can still be rolled back.`;
}
