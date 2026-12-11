import { getScriptDocs } from '../../api/scripts';
import { useI18n } from '../../i18n';
import { DocsButton } from '../docs-dialog';

export const ScriptDocs = (props: { disabled: boolean }) => {
  const { t } = useI18n();

  return (
    <DocsButton
      label={t('script.docs')}
      closeLabel={t('script.closeDocs')}
      copyLabel={t('script.copyDocs')}
      load={getScriptDocs}
      disabled={props.disabled}
    />
  );
};
