import type { TransferDTO } from './types';

export const ACTIVITY_PAGE_SIZE = 50;
export const isActiveTransfer = (status: string) =>
  ['Queued', 'Running', 'Waiting'].includes(status);
export const transferNeedsAttention = (status: string) =>
  ['Waiting', 'Failed', 'Interrupted'].includes(status);

export interface TransferRow {
  item: TransferDTO;
  section: string;
}

const SECTIONS: [string, string[]][] = [
  ['Transferring now', ['Running']],
  ['Needs your answer', ['Waiting']],
  ['Next, in this order', ['Queued']],
  ['Not transferred', ['Failed', 'Interrupted']],
  ['Finished', []],
];

/**
 * What moves now is on top, then the queue in the order in which it is worked
 * off. The list itself is newest first, the queue starts with the oldest.
 */
export function orderTransfers(newestFirst: TransferDTO[]): TransferRow[] {
  const sections = SECTIONS.map(() => [] as TransferDTO[]);
  for (const item of newestFirst) {
    const i = SECTIONS.findIndex(([, statuses]) =>
      statuses.includes(item.status)
    );
    sections[i < 0 ? SECTIONS.length - 1 : i].push(item);
  }
  for (const active of sections.slice(0, 3)) active.reverse();
  const ended = new Map(
    sections[4].map((item) => [item, Date.parse(item.finishedAt ?? '') || 0])
  );
  sections[4].sort((a, b) => ended.get(b)! - ended.get(a)!);
  return sections.flatMap((items, i) =>
    items.map((item) => ({ item, section: SECTIONS[i][0] }))
  );
}

export function pageItems<T>(
  items: T[],
  page: number,
  size = ACTIVITY_PAGE_SIZE
): T[] {
  return items.slice(Math.max(0, page) * size, (Math.max(0, page) + 1) * size);
}
