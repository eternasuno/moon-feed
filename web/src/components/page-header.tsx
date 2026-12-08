import type { JSX } from '@solidjs/web';
import { Show } from 'solid-js';
import { Icon } from './icons';

type PageHeaderProps = {
  title: string;
  /** A link above the title back to the parent page. */
  back?: { href: string; label: string };
  /** Badges or other short status shown beside the title. */
  meta?: JSX.Element;
  description?: string;
  /** Page-level actions; at most one of them is a primary button. */
  actions?: JSX.Element;
};

/** The one heading layout every authenticated page starts with. */
export const PageHeader = (props: PageHeaderProps) => (
  <header class="grid min-w-0 gap-2">
    <Show when={props.back}>
      {(back) => (
        <a
          href={back().href}
          class="link link-hover flex w-fit items-center gap-1 text-sm text-base-content/70"
        >
          <Icon name="arrowLeft" />
          {back().label}
        </a>
      )}
    </Show>
    <div class="flex min-h-10 flex-wrap items-center justify-between gap-x-4 gap-y-3">
      <div class="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-2">
        <h1 class="text-2xl font-semibold tracking-tight wrap-anywhere">
          {props.title}
        </h1>
        {props.meta}
      </div>
      <Show when={props.actions}>
        <div class="flex flex-wrap items-center gap-2">{props.actions}</div>
      </Show>
    </div>
    <Show when={props.description}>
      <p class="text-sm text-base-content/70">{props.description}</p>
    </Show>
  </header>
);
