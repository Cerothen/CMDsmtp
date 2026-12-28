import { useQueryClient } from '@tanstack/react-query';
import { useEffect } from 'react';

const APART_MS = 2_000;

/** Fetches what is on screen again after a change, at most every 2 seconds. */
export function useLive() {
  const qc = useQueryClient();
  useEffect(() => {
    let ws: WebSocket, timer: ReturnType<typeof setTimeout> | undefined, retry: ReturnType<typeof setTimeout>;
    let stopped = false, last = 0, wait = 1_000, lost = false;
    const refresh = () => {
      timer ??= setTimeout(() => { timer = undefined; last = Date.now(); void qc.invalidateQueries(); }, Math.max(300, last + APART_MS - Date.now()));
    };
    const connect = () => {
      ws = new WebSocket(`${location.protocol === 'https:' ? 'wss' : 'ws'}://${location.host}/api/ws`);
      ws.onopen = () => { wait = 1_000; if (lost) refresh(); lost = false; };
      ws.onmessage = refresh;
      ws.onclose = () => {
        if (stopped) return;
        if (!lost) void qc.invalidateQueries({ queryKey: ['session'] }); // signed out, or the program stopped
        lost = true;
        retry = setTimeout(connect, wait);
        wait = Math.min(60_000, wait * 2);
      };
    };
    connect();
    return () => { stopped = true; clearTimeout(timer); clearTimeout(retry); ws.close(); };
  }, [qc]);
}
