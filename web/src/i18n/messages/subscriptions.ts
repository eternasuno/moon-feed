export const zh = {
  'subscriptions.add': '添加订阅',
  'subscriptions.edit': '编辑',
  'subscriptions.editNamed': '编辑「{name}」',
  'subscriptions.delete': '删除',
  'subscriptions.deleteNamed': '删除「{name}」',
  'subscriptions.deleteNote':
    '使用此订阅的脚本只有在下次成功运行后才会更新输出。',
  'subscriptions.deleted': '订阅已删除。',
  'subscriptions.empty': '还没有订阅',
  'subscriptions.url': '订阅网址',
  'subscriptions.name': '名称（可选）',
  'subscriptions.maxItems': '最多条目数',
  'subscriptions.usedBy': '使用此订阅的脚本',
  'subscriptions.unused': '没有脚本使用此订阅',
  'subscriptions.save': '保存订阅',
  'subscriptions.saving': '正在保存…',
  'subscriptions.saved': '订阅已保存。',
};

export const en = {
  'subscriptions.add': 'Add subscription',
  'subscriptions.edit': 'Edit',
  'subscriptions.editNamed': 'Edit {name}',
  'subscriptions.delete': 'Delete',
  'subscriptions.deleteNamed': 'Delete {name}',
  'subscriptions.deleteNote':
    'Their outputs change only after their next successful run.',
  'subscriptions.deleted': 'Subscription deleted.',
  'subscriptions.empty': 'No subscriptions yet',
  'subscriptions.url': 'Subscription URL',
  'subscriptions.name': 'Name (optional)',
  'subscriptions.maxItems': 'Maximum items',
  'subscriptions.usedBy': 'Scripts using this subscription',
  'subscriptions.unused': 'No scripts use this subscription',
  'subscriptions.save': 'Save subscription',
  'subscriptions.saving': 'Saving…',
  'subscriptions.saved': 'Subscription saved.',
} satisfies Record<keyof typeof zh, string>;
