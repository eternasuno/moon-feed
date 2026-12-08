import type { JSX } from '@solidjs/web';
import type { ParentProps } from 'solid-js';

type CardProps = ParentProps<{
  title: string;
  description: string;
  actions: JSX.Element;
}>;

export const Card = (props: CardProps) => (
  <section class="grid min-w-0 gap-5 rounded-box border border-error/40 bg-base-100 p-5 sm:p-6">
    <header class="flex flex-wrap items-start justify-between gap-3">
      <div class="grid min-w-0 gap-1">
        <h2 class="font-semibold">{props.title}</h2>
        <p class="text-sm text-base-content/70">{props.description}</p>
      </div>
      {props.actions}
    </header>
    {props.children}
  </section>
);
