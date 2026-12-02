import type { JSX } from '@solidjs/web';
import { Show } from 'solid-js';

export const PageHeader = (props: {
  title: string;
  subtitle?: string;
  action?: JSX.Element;
}) => (
  <header class="mb-8 flex flex-wrap items-end justify-between gap-4">
    <div class="min-w-0">
      <h1 class="text-3xl font-semibold tracking-tight wrap-anywhere">
        {props.title}
      </h1>
      <Show when={props.subtitle}>
        <p class="mt-1 text-base-content/70">{props.subtitle}</p>
      </Show>
    </div>
    {props.action}
  </header>
);

export const Section = (props: {
  title: string;
  description: string;
  children: JSX.Element;
}) => (
  <section class="grid gap-x-8 gap-y-4 rounded-box border border-base-300 bg-base-100 p-5 sm:p-6 lg:grid-cols-[16rem_minmax(0,1fr)]">
    <div>
      <h2 class="font-semibold">{props.title}</h2>
      <p class="mt-1 text-sm text-base-content/70">{props.description}</p>
    </div>
    <div class="grid min-w-0 gap-4">{props.children}</div>
  </section>
);
