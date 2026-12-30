import type { ConnectionDTO, DeploymentDTO, ProjectDTO } from './types';

const ORDER = ['dev', 'test', 'prod', ''];

/** The connections of a project: development first, production last. */
export function linkedConnections(
  project: Pick<ProjectDTO, 'connectionIds'> | null,
  connections: ConnectionDTO[]
): ConnectionDTO[] {
  return connections
    .filter((item) => project?.connectionIds?.includes(item.id))
    .sort(
      (a, b) => ORDER.indexOf(a.environment) - ORDER.indexOf(b.environment)
    );
}

/** The connection a project opens with: the last chosen, else the last deployed
    to, else the first. Never one that is not linked to the project. */
export function connectionFor(
  project: Pick<ProjectDTO, 'id' | 'connectionIds'>,
  connections: ConnectionDTO[],
  lastChosen: number | undefined,
  newestRuns: DeploymentDTO[]
): number | null {
  const linked = linkedConnections(project, connections).map((item) => item.id);
  const deployed = newestRuns
    .filter((run) => run.projectId === project.id)
    .sort((a, b) => b.id - a.id)
    .map((run) => run.connectionId);
  return (
    [lastChosen, ...deployed].find(
      (id) => id !== undefined && linked.includes(id)
    ) ??
    linked[0] ??
    null
  );
}
