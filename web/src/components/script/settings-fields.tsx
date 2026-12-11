import { ApiError } from '../../api/client';

export const settingsField = (error: unknown) => {
  const field = error instanceof ApiError ? error.field : undefined;
  switch (field) {
    case 'name':
    case 'feed_ids':
    case 'interval_min':
    case 'timeout_sec':
    case 'memory_mib':
    case 'cache_mib':
      return field;
  }
};
