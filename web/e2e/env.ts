import { env } from 'node:process';

export const host = '127.0.0.1';

export const appPort = 18880;

export const fixturePort = 18881;

export const rssPort = 18882;

export const appURL = `http://${host}:${appPort}`;

export const fixtureURL = `http://${host}:${fixturePort}`;

export const rssURL = `http://${host}:${rssPort}`;

export const password = 'moonfeed-e2e-password';

export const storageState = `${env.E2E_DATA_DIR}/session.json`;
