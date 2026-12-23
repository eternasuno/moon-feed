const paths = {
  moon: 'M20 14.5A8 8 0 0 1 9.5 4a8 8 0 1 0 10.5 10.5Z',
  monitor: 'M3 4h18v12H3zM8 20h8M12 16v4',
  sun: 'M12 4V2m0 20v-2m8-8h2M2 12h2m13.7-5.7 1.4-1.4M4.9 19.1l1.4-1.4m11.4 0 1.4 1.4M4.9 4.9l1.4 1.4M16 12a4 4 0 1 1-8 0 4 4 0 0 1 8 0Z',
  rss: 'M5 19a1 1 0 1 0 0-2 1 1 0 0 0 0 2ZM4 11a9 9 0 0 1 9 9M4 4a16 16 0 0 1 16 16',
  home: 'm3 10 9-7 9 7v9a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2zM9 21v-7h6v7',
  settings:
    'M12 15a3 3 0 1 0 0-6 3 3 0 0 0 0 6Zm7.4-3a7.4 7.4 0 0 0-.1-1.2l2-1.6-2-3.4-2.4 1a7.4 7.4 0 0 0-2-1.2L14.5 3h-5l-.4 2.6a7.4 7.4 0 0 0-2 1.2l-2.4-1-2 3.4 2 1.6-.1 1.2.1 1.2-2 1.6 2 3.4 2.4-1a7.4 7.4 0 0 0 2 1.2l.4 2.6h5l.4-2.6a7.4 7.4 0 0 0 2-1.2l2.4 1 2-3.4-2-1.6c.1-.4.1-.8.1-1.2Z',
  plus: 'M12 5v14M5 12h14',
  key: 'M15 3a6 6 0 0 0-5.7 7.9L3 17.2V21h3.8l2-2v-2h2l2.3-2.3A6 6 0 1 0 15 3Zm2 5h.01',
  logout: 'M15 4h3a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2h-3M10 17l5-5-5-5M15 12H3',
  chevron: 'm6 9 6 6 6-6',
  arrowLeft: 'M19 12H5m7 7-7-7 7-7',
  copy: 'M9 9h10v10H9zM5 15V5h10',
  duplicate: 'M9 9h10v10H9zM5 15V5h10M14 11.5v5M11.5 14h5',
  link: 'M10 13a5 5 0 0 0 7.5.5l3-3a5 5 0 0 0-7.1-7.1l-1.7 1.7M14 11a5 5 0 0 0-7.5-.5l-3 3a5 5 0 0 0 7.1 7.1l1.7-1.7',
  lock: 'M7 11V7a5 5 0 0 1 10 0v4M6 11h12a2 2 0 0 1 2 2v6a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2v-6a2 2 0 0 1 2-2Zm6 4v2',
  play: 'M7 4.5v15a.5.5 0 0 0 .8.4l11-7.5a.5.5 0 0 0 0-.8l-11-7.5a.5.5 0 0 0-.8.4Z',
  pause: 'M9 6v12M15 6v12',
  sliders:
    'M4 7h9m5 0h2M4 17h3m5 0h8M18 7a2.5 2.5 0 1 1-5 0 2.5 2.5 0 0 1 5 0ZM12 17a2.5 2.5 0 1 1-5 0 2.5 2.5 0 0 1 5 0Z',
  edit: 'm4 20 1-4.5L16 4.5l3.5 3.5-11 11zM14 6.5 17.5 10',
  trash: 'M4 7h16M9 7V4h6v3M6.5 7l1 13h9l1-13M10 11v5m4-5v5',
  check: 'm5 12 5 5 9-10',
  menu: 'M4 6h16M4 12h16M4 18h16',
  close: 'm6 6 12 12M18 6 6 18',
  collapse: 'M4 4h16v16H4zM9 4v16m7-11-3 3 3 3',
  globe:
    'M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18Zm-9-9h18M12 3a14 14 0 0 1 0 18 14 14 0 0 1 0-18Z',
  book: 'M4 5a2 2 0 0 1 2-2h14v16H6a2 2 0 0 0-2 2V5Zm0 14a2 2 0 0 1 2-2h14',
} as const;

export type IconName = keyof typeof paths;

export const Icon = (props: { name: IconName; class?: string }) => (
  <svg
    class={props.class ?? 'size-4'}
    viewBox="0 0 24 24"
    fill="none"
    stroke="currentColor"
    stroke-width="1.75"
    stroke-linecap="round"
    stroke-linejoin="round"
    aria-hidden="true"
  >
    <path d={paths[props.name]} />
  </svg>
);

export const Logo = () => (
  <span class="grid size-8 shrink-0 place-items-center rounded-full bg-primary text-primary-content">
    <svg
      viewBox="0 0 24 24"
      class="size-3/5"
      aria-hidden="true"
      fill="currentColor"
    >
      <path d="M19.9 15.2A8.9 8.9 0 0 1 8.8 4.1 8.4 8.4 0 1 0 19.9 15.2Z" />
      <path d="m16.6 3 .8 2.6 2.6.8-2.6.9-.8 2.6-.9-2.6-2.6-.9 2.6-.8Z" />
    </svg>
  </span>
);
