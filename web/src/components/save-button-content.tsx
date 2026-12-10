export const SaveButtonContent = (props: {
  idleLabel: string;
  pendingLabel: string;
  pending: boolean;
  pendingClass?: string;
}) => (
  <span class="grid items-center">
    <span
      class={['col-start-1 row-start-1', { invisible: props.pending }]}
      aria-hidden={props.pending ? 'true' : undefined}
    >
      {props.idleLabel}
    </span>
    <span
      class={[
        'col-start-1 row-start-1 flex items-center gap-2',
        props.pendingClass,
        { invisible: !props.pending },
      ]}
      aria-hidden={props.pending ? undefined : 'true'}
    >
      <span class="loading loading-spinner loading-xs" aria-hidden="true" />
      {props.pendingLabel}
    </span>
  </span>
);
