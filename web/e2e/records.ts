import { type APIRequestContext, expect } from '@playwright/test';
import { appURL, fixtureURL } from './env';

const hasFeedID = (feed: unknown): feed is { id: string } =>
  typeof feed === 'object' &&
  feed !== null &&
  'id' in feed &&
  typeof feed.id === 'string';

export const createFeed = async (
  request: APIRequestContext,
  name: string,
  fixture: 'rss.xml' | 'atom.xml'
) => {
  const response = await request.post('/api/feeds', {
    headers: { Origin: appURL },
    data: { name, url: `${fixtureURL}/${fixture}` },
  });
  await expect(response).toBeOK();
  const feed: unknown = await response.json();
  if (!hasFeedID(feed)) {
    throw new Error(`Feed ${name} was created without an ID`);
  }

  return feed.id;
};
