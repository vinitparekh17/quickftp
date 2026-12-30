<script lang="ts">
  import type { IconName } from '../icons';
  import {
    Archive,
    ArrowLeft,
    ArrowRight,
    ArrowUp,
    ArrowUpDown,
    ArrowUpRight,
    Binary,
    Boxes,
    Check,
    ChevronDown,
    ChevronRight,
    ChevronUp,
    CircleCheck,
    CircleX,
    Clock3,
    CloudUpload,
    Code,
    Copy,
    Database,
    Download,
    File,
    FileArchive,
    FileCode,
    FileImage,
    FileText,
    Files,
    Folder,
    FolderKanban,
    FolderTree,
    FolderUp,
    History,
    Ellipsis,
    Info,
    LayoutDashboard,
    Loader,
    Maximize2,
    Minimize2,
    PanelLeft,
    Pencil,
    Play,
    Plus,
    RefreshCw,
    Rocket,
    RotateCcw,
    Search,
    Server,
    Settings,
    Trash2,
    TriangleAlert,
    Upload,
    X,
  } from 'lucide-svelte';

  interface Props {
    name: IconName;
    size?: number;
    title?: string;
    spin?: boolean;
  }
  let { name, size = 16, title = '', spin = false }: Props = $props();

  const icons: Record<IconName, typeof File> = {
    back: ArrowLeft,
    forward: ArrowRight,
    up: ArrowUp,
    arrowUpRight: ArrowUpRight,
    chevronDown: ChevronDown,
    chevronUp: ChevronUp,
    chevronRight: ChevronRight,
    check: Check,
    success: CircleCheck,
    error: CircleX,
    warning: TriangleAlert,
    info: Info,
    close: X,
    clock: Clock3,
    loader: Loader,
    download: Download,
    upload: Upload,
    cloudUpload: CloudUpload,
    file: File,
    fileCode: FileCode,
    fileArchive: FileArchive,
    fileImage: FileImage,
    fileText: FileText,
    binary: Binary,
    database: Database,
    archive: Archive,
    folder: Folder,
    folderTree: FolderTree,
    folderUp: FolderUp,
    files: Files,
    play: Play,
    refresh: RefreshCw,
    rollback: RotateCcw,
    dashboard: LayoutDashboard,
    server: Server,
    projects: FolderKanban,
    settings: Settings,
    history: History,
    plus: Plus,
    search: Search,
    edit: Pencil,
    trash: Trash2,
    copy: Copy,
    angular: Code,
    dotnet: Boxes,
    deploy: Rocket,
    transfer: ArrowUpDown,
    maximize: Maximize2,
    minimize: Minimize2,
    more: Ellipsis,
    panel: PanelLeft,
  };

  const Component = $derived(icons[name] ?? File);
</script>

<span class={['icon', { spin: spin || name === 'loader' }]}
  ><Component
    {size}
    strokeWidth={1.8}
    aria-hidden={title ? undefined : 'true'}
    aria-label={title || undefined}
  /></span
>

<style>
  .icon {
    display: inline-flex;
    flex: none;
    line-height: 0;
  }
  .spin {
    animation: spin 1.5s linear infinite;
  }
  @keyframes spin {
    to {
      transform: rotate(360deg);
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .spin {
      animation: none;
    }
  }
</style>
