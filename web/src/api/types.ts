export type TaskStatus =
  | "metadata"
  | "waiting"
  | "queued"
  | "downloading"
  | "streaming"
  | "paused"
  | "completed"
  | "failed";
export interface TaskFile {
  index: number;
  path: string;
  size: number;
  completed: number;
  selected: boolean;
  mediaType: "video" | "audio" | "subtitle" | "other";
  playable: "native" | "maybe" | "no";
}
export interface Task {
  id: string;
  name: string;
  magnet: string;
  status: TaskStatus;
  mode: "download" | "play_only";
  error?: string;
  totalSize: number;
  completed: number;
  progress: number;
  downSpeed: number;
  upSpeed: number;
  peers: number;
  seeders: number;
  eta?: number;
  createdAt: string;
  updatedAt: string;
  metadataStartedAt?: string;
  completedAt?: string;
  files?: TaskFile[];
}
export interface SystemStatus {
  version: string;
  diskFree: number;
  diskUsed: number;
  diskQuota: number;
  btPort: number;
  portReachability: "unknown";
  maxActiveTasks: number;
  rmvbPlayback?: boolean;
}
export interface Session {
  authenticated: boolean;
  authEnabled: boolean;
}
