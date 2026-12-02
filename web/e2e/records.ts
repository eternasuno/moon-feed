import { type APIRequestContext, expect } from '@playwright/test';
import { appURL, fixtureURL } from './env';

export const createSubscription = async (
  request: APIRequestContext,
  name: string,
  feed: 'rss.xml' | 'atom.xml'
) => {
  const response = await request.post('/api/subscriptions', {
    headers: { Origin: appURL },
    data: { name, url: `${fixtureURL}/${feed}` },
  });
  await expect(response).toBeOK();
  const subscription: unknown = await response.json();
  if (
    typeof subscription !== 'object' ||
    subscription === null ||
    !('id' in subscription) ||
    typeof subscription.id !== 'string'
  ) {
    throw new Error(`Subscription ${name} was created without an ID`);
  }

  return subscription.id;
};
