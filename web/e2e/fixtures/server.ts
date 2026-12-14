import {
  createServer,
  type IncomingMessage,
  type ServerResponse,
} from 'node:http';
import { isDeepStrictEqual } from 'node:util';
import { fixturePort, fixtureURL, host } from '../env.ts';

const rss = `<?xml version="1.0"?>
<rss version="2.0">
  <channel>
    <title>新闻 RSS</title>
    <link>${fixtureURL}</link>
    <description>本地新闻</description>
    <item>
      <guid isPermaLink="false">rss-news</guid>
      <title>RSS 新闻条目</title>
      <link>${fixtureURL}/news</link>
      <description>新闻摘要</description>
      <pubDate>Thu, 01 Jan 2026 00:00:00 GMT</pubDate>
    </item>
  </channel>
</rss>`;

const atom = `<?xml version="1.0"?>
<feed xmlns="http://www.w3.org/2005/Atom">
  <title>期刊 Atom</title>
  <id>${fixtureURL}/atom.xml</id>
  <link href="${fixtureURL}/journal" />
  <updated>2026-01-01T00:00:00Z</updated>
  <author><name>Moonfeed</name></author>
  <entry>
    <id>${fixtureURL}/journal/1</id>
    <title>Atom 期刊条目</title>
    <link href="${fixtureURL}/journal/1" />
    <summary>期刊摘要</summary>
    <updated>2026-01-01T00:00:00Z</updated>
  </entry>
</feed>`;

// 月の記事 encoded as Shift_JIS; the page declares its charset only in a meta tag.
const sjisTitle = Buffer.from('8c8e82cc8b4c8e96', 'hex');
const paragraph =
  'The moon rises over the quiet harbour and the fishermen return with their nets. ' +
  'Every evening the light changes slowly across the water, painting the boats silver.';
const article = Buffer.concat([
  Buffer.from('<html><head><meta charset="shift_jis"><title>'),
  sjisTitle,
  Buffer.from('</title></head><body><article><h1>'),
  sjisTitle,
  Buffer.from(
    `</h1><p>${paragraph.repeat(3)}</p><p>${paragraph.repeat(3)}</p>`
  ),
  Buffer.from('</article></body></html>'),
]);

const links = `<!doctype html>
<html><body>
  <ul class="links">
    <li><a href="/rss.xml">RSS</a></li>
    <li><a>Missing URL</a></li>
    <li><a href="/atom.xml">Atom</a></li>
  </ul>
  <a href="/article.html">Article</a>
</body></html>`;

// A minimal OpenAI-compatible chat endpoint; each answer reports 1500 tokens.
const chat = (request: IncomingMessage, response: ServerResponse) => {
  let body = '';
  request.on('data', (chunk) => {
    body += chunk;
  });
  request.on('end', () => {
    if (request.headers.authorization !== 'Bearer e2e-key') {
      response.writeHead(401).end();
      return;
    }

    const json = JSON.parse(body).response_format?.type === 'json_object';
    const content = json
      ? '```json\n{"label": "positive"}\n```'
      : 'fixture reply';
    response.writeHead(200, { 'Content-Type': 'application/json' });
    response.end(
      JSON.stringify({
        choices: [{ message: { role: 'assistant', content } }],
        usage: { prompt_tokens: 1000, completion_tokens: 500 },
      })
    );
  });
};

const decisionRequest = {
  model: 'fixture-decider',
  state: 'Sponsored laptop review',
  questions: {
    ad: { type: 'noul', instructions: 'Is this an ad?' },
    topic: {
      type: 'choice',
      instructions: 'Select a topic',
      criteria: { tech: 'Technology', other: 'Other' },
    },
  },
};

const decisionResponse = {
  model: 'fixture-decider',
  answers: {
    ad: { type: 'noul', noul: 0.9 },
    topic: {
      type: 'choice',
      choice: 'tech',
      confidence: 0.8,
      probabilities: { tech: 0.9, other: 0.1 },
    },
  },
  usage: { input_tokens: 7, output_tokens: 1 },
};

const decide = (request: IncomingMessage, response: ServerResponse) => {
  if (request.method !== 'POST') {
    response.writeHead(405).end();
    return;
  }

  if (request.headers.authorization !== 'Bearer e2e-decision-key') {
    response.writeHead(401).end();
    return;
  }

  let body = '';
  request.on('data', (chunk) => {
    body += chunk;
  });
  request.on('end', () => {
    let payload: unknown;
    try {
      payload = JSON.parse(body);
    } catch {
      response.writeHead(400).end();
      return;
    }

    if (!isDeepStrictEqual(payload, decisionRequest)) {
      response.writeHead(400).end();
      return;
    }

    response.writeHead(200, { 'Content-Type': 'application/json' });
    response.end(JSON.stringify(decisionResponse));
  });
};

const server = createServer((request, response) => {
  switch (request.url) {
    case '/rss.xml':
      response.writeHead(200, { 'Content-Type': 'application/rss+xml' });
      response.end(rss);
      break;
    case '/atom.xml':
      response.writeHead(200, { 'Content-Type': 'application/atom+xml' });
      response.end(atom);
      break;
    case '/article.html':
      response.writeHead(200, { 'Content-Type': 'text/html' });
      response.end(article);
      break;
    case '/links.html':
      response.writeHead(200, { 'Content-Type': 'text/html' });
      response.end(links);
      break;
    case '/llm/chat/completions':
      chat(request, response);
      break;
    case '/decide':
      decide(request, response);
      break;
    case '/unavailable.xml':
      response.writeHead(503).end();
      break;
    default:
      response.writeHead(404).end();
  }
});

server.listen(fixturePort, host);
