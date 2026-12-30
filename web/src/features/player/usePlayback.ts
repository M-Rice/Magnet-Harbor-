import { useRef, useState } from "react";
/** Coordinates media feedback and throttled local playback checkpoints. */
export function usePlayback(key: string) {
  const video = useRef<HTMLVideoElement>(null);
  const [state, setState] = useState("loading");
  const [attempt, setAttempt] = useState(0);
  const [resume, setResume] = useState(0);
  const lastSave = useRef(0);
  function loaded() {
    setState("ready");
    setResume(savedPosition(key, video.current?.duration ?? 0));
  }
  function save() {
    const now = Date.now();
    if (now - lastSave.current < 5000) return;
    lastSave.current = now;
    try {
      localStorage.setItem(key, String(video.current?.currentTime ?? 0));
    } catch {
      setResume(0);
    }
  }
  function ended() {
    try {
      localStorage.removeItem(key);
    } catch {
      setResume(0);
    }
    setState("ended");
  }
  function continuePlayback() {
    if (video.current) {
      video.current.currentTime = resume;
      void video.current.play().catch(() => setState("paused"));
    }
    setResume(0);
  }
  function retry() {
    setState("loading");
    setAttempt((n) => n + 1);
  }
  function start() {
    void video.current?.play().catch(() => setState("error"));
  }
  return {
    video,
    state,
    setState,
    attempt,
    resume,
    setResume,
    loaded,
    save,
    ended,
    continuePlayback,
    retry,
    start,
  };
}

function savedPosition(key: string, duration: number): number {
  try {
    const seconds = Number(localStorage.getItem(key));
    return seconds > 5 && seconds < duration - 5 ? seconds : 0;
  } catch {
    return 0;
  }
}
