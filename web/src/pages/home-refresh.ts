import { createEffect, createMemo, createSignal } from 'solid-js';
import { list, stats } from '../api/scripts';
import type { ScriptSummary, Stats } from '../api/types';
import { withAbort } from '../resources';

const pollDelay = 30_000;

const maxWakeDelay = 3_600_000;

const loadScripts = async (signal: AbortSignal) => ({
  scripts: await list(signal),
  loadedAt: Date.now(),
});

type ScriptList = Awaited<ReturnType<typeof loadScripts>>;

const nextDue = (scripts: Array<ScriptSummary>) => {
  let earliest = Infinity;
  for (const script of scripts) {
    if (script.state === 'running') return 0;
    if (script.status === 'active' && script.next_run_at !== null) {
      earliest = Math.min(earliest, script.next_run_at);
    }
  }

  return earliest;
};

class HomeRefresh {
  private timer?: number;
  private busy = false;
  private pending = false;

  constructor(
    private readonly signal: AbortSignal,
    private readonly applyList: (data: ScriptList) => void,
    private readonly applyStats: (data: Stats) => void
  ) {}

  start = (scripts: Array<ScriptSummary>) => {
    document.addEventListener('visibilitychange', this.visibilityChanged);
    this.schedule(scripts);

    return () => {
      window.clearTimeout(this.timer);
      document.removeEventListener('visibilitychange', this.visibilityChanged);
    };
  };

  private readonly visibilityChanged = () => {
    if (document.visibilityState === 'hidden') {
      window.clearTimeout(this.timer);
    } else {
      void this.refresh();
    }
  };

  private schedule(scripts: Array<ScriptSummary>, failed = false) {
    if (this.signal.aborted || document.visibilityState === 'hidden') return;

    const due = nextDue(scripts);
    if (failed || due <= Date.now()) {
      this.timer = window.setTimeout(this.refresh, pollDelay);
    } else if (due !== Infinity) {
      this.wakeAt(due);
    }
  }

  private wakeAt(due: number) {
    if (this.signal.aborted || document.visibilityState === 'hidden') return;

    const delay = due - Date.now();
    if (delay <= 0) {
      void this.refresh();
      return;
    }

    this.timer = window.setTimeout(
      () => this.wakeAt(due),
      Math.min(delay, maxWakeDelay)
    );
  }

  refresh = async () => {
    if (this.signal.aborted) return;
    if (this.busy || document.visibilityState === 'hidden') {
      this.pending = true;
      return;
    }

    window.clearTimeout(this.timer);
    this.busy = true;
    this.pending = false;
    const [rows, counts] = await Promise.allSettled([
      loadScripts(this.signal).then((data) => {
        if (!this.signal.aborted) this.applyList(data);

        return data.scripts;
      }),
      stats(this.signal).then((data) => {
        if (!this.signal.aborted) this.applyStats(data);
      }),
    ]);
    if (this.signal.aborted) return;

    this.busy = false;
    if (this.pending) {
      void this.refresh();
    } else if (rows.status === 'rejected') {
      this.schedule([], true);
    } else {
      this.schedule(rows.value, counts.status === 'rejected');
    }
  };
}

export const useHomeRefresh = (signal: AbortSignal) => {
  const initialStats = createMemo(() => withAbort(stats), {
    name: 'home stats',
  });
  const initialList = createMemo(() => withAbort(loadScripts), {
    name: 'home scripts',
  });
  const [latestList, setList] = createSignal<ScriptList | undefined>(
    undefined,
    {
      name: 'refreshed home scripts',
    }
  );
  const [latestStats, setStats] = createSignal<Stats | undefined>(undefined, {
    name: 'refreshed home stats',
  });
  const controller = new HomeRefresh(signal, setList, setStats);
  createEffect(
    () => {
      initialStats();

      return initialList().scripts;
    },
    controller.start,
    { name: 'start home refresh' }
  );
  const data = () => latestList() ?? initialList();

  return {
    scripts: () => data().scripts,
    loadedAt: () => data().loadedAt,
    counts: () => latestStats() ?? initialStats(),
    refresh: controller.refresh,
  };
};
