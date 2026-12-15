type LeaveGuard = () => Promise<boolean>;

let current: LeaveGuard | undefined;

export const registerLeaveGuard = (confirm: LeaveGuard) => {
  current = confirm;

  return () => {
    if (current === confirm) current = undefined;
  };
};

export const confirmLeave = () => current?.() ?? Promise.resolve(true);
