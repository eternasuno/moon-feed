const paths = {
  moon: 'M20.4 14.6A8.5 8.5 0 0 1 9.4 3.6a8.5 8.5 0 1 0 11 11Z',
  sun: 'M12 4V2m0 20v-2m8-8h2M2 12h2m13.7-5.7 1.4-1.4M4.9 19.1l1.4-1.4m11.4 0 1.4 1.4M4.9 4.9l1.4 1.4M16 12a4 4 0 1 1-8 0 4 4 0 0 1 8 0Z',
  monitor: 'M4 5h16v11H4zM8 20h8m-4-4v4',
  rss: 'M5 19a1 1 0 1 0 0-2 1 1 0 0 0 0 2ZM4 11a9 9 0 0 1 9 9M4 4a16 16 0 0 1 16 16',
  home: 'm3 10 9-7 9 7v9a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2zM9 21v-7h6v7',
  list: 'M8 6h12M8 12h12M8 18h12M4 6h.01M4 12h.01M4 18h.01',
  settings:
    'M12 15a3 3 0 1 0 0-6 3 3 0 0 0 0 6Zm7.4-3a7.4 7.4 0 0 0-.1-1.2l2-1.6-2-3.4-2.4 1a7.4 7.4 0 0 0-2-1.2L14.5 3h-5l-.4 2.6a7.4 7.4 0 0 0-2 1.2l-2.4-1-2 3.4 2 1.6-.1 1.2.1 1.2-2 1.6 2 3.4 2.4-1a7.4 7.4 0 0 0 2 1.2l.4 2.6h5l.4-2.6a7.4 7.4 0 0 0 2-1.2l2.4 1 2-3.4-2-1.6c.1-.4.1-.8.1-1.2Z',
  plus: 'M12 5v14M5 12h14',
  logout: 'M15 4h3a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2h-3M10 17l5-5-5-5M15 12H3',
  menu: 'M4 6h16M4 12h16M4 18h16',
  close: 'm6 6 12 12M18 6 6 18',
  collapse: 'M4 4h16v16H4zM9 4v16m7-11-3 3 3 3',
  expand: 'M4 4h16v16H4zM9 4v16m5-11 3 3-3 3',
  chevron: 'm6 9 6 6 6-6',
  arrowLeft: 'M19 12H5m7 7-7-7 7-7',
  copy: 'M9 9h10v10H9zM5 15V5h10',
  refresh: 'M20 11a8 8 0 0 0-14.9-3M4 4v4h4m-4 5a8 8 0 0 0 14.9 3M20 20v-4h-4',
  code: 'm8 8-4 4 4 4m8-8 4 4-4 4m-2-12-4 16',
  save: 'M5 4h11l3 3v13H5zM8 4v5h7M8 20v-6h8v6',
  alert:
    'M12 9v4m0 4h.01M10.3 3.9 2.4 18a2 2 0 0 0 1.7 3h15.8a2 2 0 0 0 1.7-3L13.7 3.9a2 2 0 0 0-3.4 0Z',
  check: 'm5 12 5 5 9-10',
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

export const Logo = (props: { class?: string }) => (
  <span
    class={[
      'grid shrink-0 place-items-center rounded-xl bg-neutral text-neutral-content',
      props.class ?? 'size-9',
    ]}
  >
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
