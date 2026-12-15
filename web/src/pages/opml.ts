export type OpmlEntry = { url: string; name?: string };

type ParseResult =
  | { entries: Array<OpmlEntry> }
  | { error: 'invalid' | 'empty' };

export const parseOpml = (text: string): ParseResult => {
  const xml = new DOMParser().parseFromString(text, 'text/xml');
  if (xml.querySelector('parsererror')) return { error: 'invalid' };

  const entries: Array<OpmlEntry> = [];
  for (const outline of xml.querySelectorAll('outline')) {
    const url = outline.getAttribute('xmlUrl')?.trim();
    if (!url) continue;

    const name =
      outline.getAttribute('title')?.trim() ||
      outline.getAttribute('text')?.trim();
    entries.push(name ? { url, name } : { url });
  }

  return entries.length ? { entries } : { error: 'empty' };
};
