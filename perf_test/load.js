import http from 'k6/http';
import { check } from 'k6';
import exec from 'k6/execution';
import { SharedArray } from 'k6/data';

const write = __ENV.PHASE === 'create';
const rows = Number(__ENV.ROWS);
const vus = Number(__ENV.CLIENTS);
const api = 'http://127.0.0.1:' + __ENV.ADS_PORT + '/api';
const credentials = new SharedArray('sessions', () => JSON.parse(open(__ENV.CREDS)));
const categories = __ENV.CATEGORIES.split(',').map(Number);
const products = ['Городской велосипед', 'Смартфон', 'Ноутбук'];
const colors = ['чёрный', 'зелёный', 'белый', 'серебристый', 'синий'];
const districts = ['Сокол', 'Хамовники', 'Митино', 'Аэропорт', 'Строгино'];

export const options = {
  scenarios: { load: write
    ? { executor: 'shared-iterations', vus, iterations: rows, maxDuration: '60m' }
    : { executor: 'constant-vus', vus, duration: __ENV.DURATION } },
  thresholds: {
    checks: ['rate==1'],
    http_req_failed: ['rate==0'],
    iterations: [write ? 'count==' + rows : 'count>0'],
  },
  summaryTrendStats: ['avg', 'med', 'p(90)', 'p(95)', 'p(99)', 'max'],
};

function create(i, seller) {
  const account = credentials[seller];
  const kind = i % products.length;
  const title = products[kind] + ' ' + (100 + i % 900) + ', ' + colors[Math.floor(i / 100) % 5];
  const body = {
    title, category_id: categories[kind], photo_ids: [i + 1],
    price: String(3000 + (i * 7919) % 87000),
    condition: i % 7 ? 'used_good' : 'new',
    description: 'Полный комплект. ' + 'Дополнительные фотографии по запросу. '.repeat(1 + i % 3)
      + 'Можно проверить при встрече.',
    address: 'Москва, район ' + districts[i % 5], publish: true,
  };
  return http.post(api + '/listings', JSON.stringify(body), {
    cookies: { session_id: account.session },
    headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': account.token },
  });
}

const moderation = __ENV.PHASE.endsWith('_moderation');
const pages = !write ? new SharedArray('expected pages', () => JSON.parse(open(__ENV.PAGES))) : [];

function validMine(page, seller) {
  const size = rows / 100;
  const expected = pages[seller][moderation ? 'moderation' : 'all'];
  return page.counts.all === size && page.counts.moderation === size / 10
    && page.counts.active === size * 9 / 10
    && page.total === (moderation ? size / 10 : size)
    && page.items.length === Math.min(20, page.total)
    && page.items.every((item, n) => item.id === expected[n] && item.image_url
      && (!moderation || item.status === 'moderation'));
}

export default function () {
  const i = exec.scenario.iterationInTest;
  const seller = i % 100;
  const res = write ? create(i, seller)
    : http.get(api + '/me/listings?limit=20' + (moderation ? '&status=moderation' : ''),
      { cookies: { session_id: credentials[seller].session } });
  let ok = false;
  try {
    const data = res.json();
    ok = write ? res.status === 201 && data.id > 0 && data.status === 'moderation'
      : res.status === 200 && validMine(data, seller);
  } catch (_) {
    ok = false;
  }
  if (!check(res, { 'expected status and payload': () => ok }) && i < 10) {
    console.error(res.status, String(res.body).slice(0, 250));
  }
}

export function handleSummary(data) {
  const m = data.metrics;
  const result = {
    phase: __ENV.PHASE, vus, seconds: data.state.testRunDurationMs / 1000,
    requests: m.http_reqs.values.count, rps: m.http_reqs.values.rate,
    httpErrors: m.http_req_failed.values.passes, invalid: m.checks.values.fails,
    ms: m.http_req_duration.values,
  };
  return { stdout: JSON.stringify(result) + '\n',
    [__ENV.REPORT]: JSON.stringify(data, null, 2) };
}
