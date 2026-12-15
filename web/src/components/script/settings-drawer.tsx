import { createUniqueId } from 'solid-js';
import { useI18n } from '../../i18n';
import { backdropDismiss } from '../backdrop-dismiss';
import { Icon } from '../icons';
import { DeleteScript } from './delete-script';
import { ScriptSettings } from './script-settings';
import type { Workspace, WorkspaceProps } from './use-workspace';

export const SettingsDrawer = (
  props: WorkspaceProps & { workspace: Workspace; onDeleted: () => void }
) => {
  const { t } = useI18n();
  const id = createUniqueId();
  const { refs, blocked, saved, errors } = props.workspace;
  const close = () => refs.drawer?.close();
  const backdrop = backdropDismiss(close);

  return (
    <dialog
      ref={(dialog) => {
        refs.drawer = dialog;
      }}
      {...backdrop}
      data-settings-drawer
      aria-labelledby={id}
      class="fixed inset-y-0 right-0 left-auto m-0 h-dvh max-h-none w-full max-w-none translate-x-full overflow-hidden bg-base-200 p-0 text-base-content shadow-xl transition-[translate,overlay,display] transition-discrete duration-200 ease-out backdrop:bg-black/40 backdrop:opacity-0 backdrop:transition-[opacity,overlay,display] backdrop:transition-discrete backdrop:duration-200 open:translate-x-0 open:backdrop:opacity-100 sm:max-w-lg starting:open:translate-x-full starting:open:backdrop:opacity-0"
    >
      <div class="flex h-full flex-col">
        <header class="flex items-center justify-between gap-3 border-b border-base-300 bg-base-100 p-4">
          <h2 id={id} class="text-lg font-semibold">
            {t('script.settingsTitle')}
          </h2>
          <button
            type="button"
            class="btn btn-ghost btn-square"
            aria-label={t('script.closeSettings')}
            onClick={close}
          >
            <Icon name="close" />
          </button>
        </header>
        <div class="min-h-0 flex-1 overflow-y-auto overscroll-contain p-4">
          <fieldset class="grid min-w-0 gap-5" disabled={blocked()}>
            <ScriptSettings
              initial={props.initial}
              defaults={props.defaults}
              error={errors.fieldError()}
            />
            <DeleteScript
              script={saved()}
              disabled={blocked()}
              onDeleted={props.onDeleted}
            />
          </fieldset>
        </div>
        <footer class="flex justify-end border-t border-base-300 bg-base-100 p-4">
          <button type="button" class="btn btn-primary" onClick={close}>
            {t('script.done')}
          </button>
        </footer>
      </div>
    </dialog>
  );
};
