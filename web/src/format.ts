const units: ReadonlyArray<readonly [Intl.RelativeTimeFormatUnit, number]> = [
  ['year', 365 * 24 * 3600],
  ['month', 30 * 24 * 3600],
  ['day', 24 * 3600],
  ['hour', 3600],
  ['minute', 60],
];

const relativeTimeFormats = new Map<string, Intl.RelativeTimeFormat>();

const dateTimeFormats = new Map<string, Intl.DateTimeFormat>();

const tokenFormats = new Map<string, Intl.NumberFormat>();

export const formatTokens = (value: number, locale: string): string => {
  let format = tokenFormats.get(locale);
  if (!format) {
    format = new Intl.NumberFormat(locale, { maximumFractionDigits: 1 });
    tokenFormats.set(locale, format);
  }

  const k = Math.round(value / 100) / 10;
  if (k < 1000) return `${format.format(k)}K`;

  const m = Math.round(value / 100_000) / 10;
  if (m < 1000) return `${format.format(m)}M`;

  return `${format.format(value / 1_000_000_000)}B`;
};

export const formatBytes = (bytes: number) => {
  if (bytes < 1024) return `${bytes} B`;

  const kib = bytes / 1024;
  if (kib < 1024) return `${Math.round(kib * 10) / 10} KiB`;

  return `${Math.round((kib / 1024) * 10) / 10} MiB`;
};

export const formatRelative = (value: number, now: number, locale: string) => {
  let format = relativeTimeFormats.get(locale);
  if (!format) {
    format = new Intl.RelativeTimeFormat(locale, { numeric: 'auto' });
    relativeTimeFormats.set(locale, format);
  }

  const seconds = Math.trunc((value - now) / 1000);
  for (const [unit, size] of units) {
    if (Math.abs(seconds) >= size) {
      return format.format(Math.trunc(seconds / size), unit);
    }
  }

  return format.format(seconds, 'second');
};

export const formatDateTime = (value: number, locale: string) => {
  let format = dateTimeFormats.get(locale);
  if (!format) {
    format = new Intl.DateTimeFormat(locale, {
      dateStyle: 'medium',
      timeStyle: 'short',
    });
    dateTimeFormats.set(locale, format);
  }

  return format.format(value);
};

export const safeHttpUrl = (value: string | null | undefined) => {
  if (!value) {
    return undefined;
  }

  try {
    const url = new URL(value);

    return url.protocol === 'https:' || url.protocol === 'http:'
      ? url.href
      : undefined;
  } catch {
    return undefined;
  }
};
