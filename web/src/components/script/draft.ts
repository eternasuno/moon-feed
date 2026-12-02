export const createDraft = (scriptId: string) => {
  const key = `moonfeed.draft.${scriptId}`;
  let pending: number | undefined;
  let pendingCode: string | null = null;

  const read = () => {
    try {
      return localStorage.getItem(key);
    } catch {
      return null;
    }
  };

  const write = (code: string | null) => {
    window.clearTimeout(pending);
    pending = undefined;
    try {
      if (code === null) {
        localStorage.removeItem(key);
      } else {
        localStorage.setItem(key, code);
      }
    } catch {
      // Editing and saving remain available if local storage is unavailable.
      return;
    }
  };

  return {
    read,
    write,
    schedule: (code: string | null) => {
      window.clearTimeout(pending);
      pendingCode = code;
      pending = window.setTimeout(() => write(pendingCode), 350);
    },
    flush: () => {
      if (pending !== undefined) write(pendingCode);
    },
  };
};
