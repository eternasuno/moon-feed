import type { JSX } from '@solidjs/web';
import { type ParentProps, Show } from 'solid-js';

type CardProps = ParentProps<{
  title?: string;
  description?: string;
  /** Actions shown beside the title. */
  actions?: JSX.Element;
  tone?: 'danger';
  class?: string;
}>;

/** A base-100 panel on the base-200 page; the only surface pages use. */
export const Card = (props: CardProps) => (
  <section
    class={[
      'grid min-w-0 gap-5 rounded-box border bg-base-100 p-5 sm:p-6',
      props.tone === 'danger' ? 'border-error/40' : 'border-base-300',
      props.class,
    ]}
  >
    <Show when={props.title || props.actions}>
      <header class="flex flex-wrap items-start justify-between gap-3">
        <div class="grid min-w-0 gap-1">
          <Show when={props.title}>
            <h2 class="font-semibold">{props.title}</h2>
          </Show>
          <Show when={props.description}>
            <p class="text-sm text-base-content/70">{props.description}</p>
          </Show>
        </div>
        {props.actions}
      </header>
    </Show>
    {props.children}
  </section>
);
