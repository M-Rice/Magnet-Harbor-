import type { TaskFile } from "../api/types";

/** Creates the player route for an explicitly chosen torrent file. */
export function playerPath(id: string, index: number): string {
  return "/play/" + id + "/" + index;
}

/** Identifies RealMedia containers requiring server-side conversion. */
export function isRealMedia(file: TaskFile): boolean {
  return /\.rm(?:vb)?$/i.test(file.path);
}

/** Reports whether this file has an available browser playback route. */
export function canPlay(file: TaskFile, rmvbPlayback: boolean): boolean {
  if (isRealMedia(file)) return rmvbPlayback;
  return ["video", "audio"].includes(file.mediaType) && file.playable !== "no";
}

/** Builds the authenticated endpoint for a selected file action. */
export function fileActionPath(
  id: string,
  index: number,
  action: "stream" | "transcode" | "download",
): string {
  return "/api/tasks/" + id + "/files/" + index + "/" + action;
}
