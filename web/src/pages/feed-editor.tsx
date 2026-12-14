import { Show } from 'solid-js';
import { create, update } from '../api/feeds';
import type { Feed, FeedInput } from '../api/types';
import { ModalDialog } from '../components/confirm-dialog';
import { ErrorAlert } from '../components/feedback';
import { FormActions } from '../components/form-actions';
import {
  fieldError,
  formError,
  readOptionalNumber,
  TextField,
} from '../components/form-fields';
import { InheritableNumberField } from '../components/inheritable-number-field';
import { useToast } from '../components/toast';
import { useI18n } from '../i18n';
import { useSubmission } from './submission';

type EditorProps = {
  feed?: Feed;
  defaultMaxItems: number;
  onClose: () => void;
  onSaved: () => void;
};

const readInput = (data: FormData): FeedInput => {
  const name = String(data.get('name')).trim();

  return {
    url: String(data.get('url')).trim(),
    name: name || undefined,
    max_items: readOptionalNumber(data, 'max_items'),
  };
};

const useSaveFeed = (props: EditorProps) => {
  const { t } = useI18n();
  const { show } = useToast();
  const save = (input: FeedInput, signal: AbortSignal) => {
    const feed = props.feed;

    return feed ? update(feed.id, input, signal) : create(input, signal);
  };

  return useSubmission(readInput, save, () => {
    show(() => t('feeds.saved'));
    props.onSaved();
  });
};

export const FeedEditor = (props: EditorProps) => {
  const { t } = useI18n();
  const save = useSaveFeed(props);
  let form: HTMLFormElement | undefined;

  return (
    <ModalDialog
      open
      title={t(props.feed ? 'feeds.editTitle' : 'feeds.add')}
      pending={save.pending()}
      onClose={props.onClose}
    >
      <form
        ref={form}
        class="grid min-w-0 gap-4"
        onSubmit={save.submit}
        onInput={save.clearError}
      >
        <FeedFields
          feed={props.feed}
          defaultMaxItems={props.defaultMaxItems}
          pending={save.pending()}
          error={save.error()}
        />
        <Show when={formError(save.error(), form)}>
          {(error) => <ErrorAlert error={error()} />}
        </Show>
        <FormActions
          idleLabel={t('feeds.save')}
          pendingLabel={t('feeds.saving')}
          pending={save.pending()}
          onCancel={props.onClose}
        />
      </form>
    </ModalDialog>
  );
};

const FeedFields = (props: {
  feed?: Feed;
  defaultMaxItems: number;
  pending: boolean;
  error: unknown;
}) => {
  const { t } = useI18n();

  return (
    <fieldset disabled={props.pending} class="grid min-w-0 gap-4">
      <TextField
        name="url"
        type="url"
        label={t('feeds.url')}
        hint={t('feeds.url.hint')}
        value={props.feed?.url ?? ''}
        required
        error={fieldError(props.error, 'url')}
      />
      <TextField
        name="name"
        label={t('feeds.name')}
        placeholder={t('feeds.name.placeholder')}
        value={props.feed?.name ?? ''}
        error={fieldError(props.error, 'name')}
      />
      <InheritableNumberField
        name="max_items"
        label={t('feeds.maxItems')}
        description={t('feeds.maxItems.hint')}
        unit={t('settings.unit.items')}
        min={1}
        max={500}
        value={props.feed?.max_items ?? null}
        global={props.defaultMaxItems}
        error={fieldError(props.error, 'max_items')}
      />
    </fieldset>
  );
};
