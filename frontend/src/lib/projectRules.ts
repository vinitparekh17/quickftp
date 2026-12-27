/** Which files a project publishes, and which it leaves alone on the server. */
export interface ProjectRules {
  include: string[];
  exclude: string[];
  keep: string[];
}

/** The same list as DefaultKeep in internal/projecthandler/handler.go. */
export const DEFAULT_KEEP = [
  '*.sh',
  '*.bat',
  '*.cmd',
  '*.ps1',
  '*license*',
  '*licence*',
  '*.lic',
  '*.config',
  'appsettings*.json',
  '.env*',
  '.htaccess',
  '.well-known',
];

/** Projects saved before the keep list existed use the default list. */
export function readRules(json: string | undefined): ProjectRules {
  const list = (value: unknown): string[] =>
    Array.isArray(value) ? value : [];
  let parsed: any = {};
  try {
    parsed = JSON.parse(json || '{}') ?? {};
  } catch {
    // Unreadable rules: show the defaults.
  }
  return {
    include: list(parsed.include),
    exclude: list(parsed.exclude),
    keep: Array.isArray(parsed.keep) ? parsed.keep : DEFAULT_KEEP,
  };
}

export const RUNTIMES = [
  { id: '', label: 'Any system (portable, largest)' },
  { id: 'win-x64', label: 'Windows 64-bit' },
  { id: 'win-x86', label: 'Windows 32-bit' },
  { id: 'win-arm64', label: 'Windows ARM' },
  { id: 'linux-x64', label: 'Linux 64-bit' },
  { id: 'linux-arm64', label: 'Linux ARM' },
];

/** The build command for one system. .NET itself is never included. */
export const publishCommand = (runtime: string) =>
  'dotnet publish -c Release' +
  (runtime ? ` -r ${runtime} --self-contained false` : '');

/** The system a build command publishes for, or null for a command of one's own. */
export function publishRuntime(command: string): string | null {
  const plain = command.trim().replace(/\s+/g, ' ');
  return RUNTIMES.find(({ id }) => publishCommand(id) === plain)?.id ?? null;
}
