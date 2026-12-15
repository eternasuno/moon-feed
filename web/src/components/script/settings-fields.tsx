import { ApiError } from '../../api/client';

export const settingsField = (error: unknown) => {
  const field = error instanceof ApiError ? error.field : undefined;
  switch (field) {
    case 'name':
      return { field, target: 'header' } as const;
    case 'feed_ids':
      return { field, target: 'feeds' } as const;
    case 'auth_required':
    case 'status':
    case 'interval_min':
    case 'timeout_sec':
    case 'memory_mib':
    case 'cache_mib':
      return { field, target: 'settings' } as const;
  }
};
