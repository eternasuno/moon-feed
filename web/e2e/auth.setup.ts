import { expect, test } from '@playwright/test';
import { appURL, password, storageState } from './env';

test('Prepare an authenticated session', async ({ request }) => {
  const response = await request.post('/api/login', {
    headers: { Origin: appURL },
    data: { password },
  });
  await expect(response).toBeOK();
  await request.storageState({ path: storageState });
});
