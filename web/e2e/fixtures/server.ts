import { createServer } from 'node:http';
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
    case '/unavailable.xml':
      response.writeHead(503).end();
      break;
    default:
      response.writeHead(404).end();
  }
});

server.listen(fixturePort, host);
