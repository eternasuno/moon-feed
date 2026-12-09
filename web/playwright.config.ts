import { randomBytes } from 'node:crypto';
import { env } from 'node:process';
import { defineConfig } from '@playwright/test';
import {
  appPort,
  appURL,
  fixtureURL,
  host,
  password,
  rssPort,
  rssURL,
  storageState,
} from './e2e/env';

const { E2E_MOONFEED_BIN, E2E_DATA_DIR } = env;

if (!E2E_MOONFEED_BIN || !E2E_DATA_DIR) {
  throw new Error(
    'Run devenv --profile e2e shell -- e2e to configure Moonfeed'
  );
}

export default defineConfig({
  testDir: './e2e',
  workers: 1,
  use: {
    baseURL: appURL,
    locale: 'zh-CN',
    trace: 'retain-on-failure',
  },
  projects: [
    { name: 'setup', testMatch: '**/auth.setup.ts' },
    {
      name: 'chromium',
      testMatch: '**/*.spec.ts',
      dependencies: ['setup'],
      use: { storageState },
    },
  ],
  webServer: [
    {
      name: 'Moonfeed',
      command: 'exec "$E2E_MOONFEED_BIN"',
      url: `${appURL}/healthz`,
      env: {
        E2E_MOONFEED_BIN,
        APP_PASSWORD: password,
        APP_URL: appURL,
        ADMIN_HOST: host,
        PORT: String(appPort),
        RSS_URL: rssURL,
        RSS_PORT: String(rssPort),
        DATA_DIR: E2E_DATA_DIR,
        SESSION_SECRET: randomBytes(32).toString('hex'),
        ALLOW_PRIVATE_NETWORK: 'true',
      },
      gracefulShutdown: { signal: 'SIGTERM', timeout: 5000 },
    },
    {
      name: 'Feed fixtures',
      command: 'exec node e2e/fixtures/server.ts',
      url: `${fixtureURL}/rss.xml`,
    },
  ],
});
