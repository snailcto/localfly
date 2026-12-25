const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');

function setup() {
  let requests = 0, ok = true;
  const marked = { dataset: { i18n: '发送' }, textContent: '发送' };
  const userContent = { textContent: '发送' };
  const attribute = {
    values: { 'data-i18n-title': '发送', title: '发送' }, writes: 0,
    getAttribute(key) { return this.values[key]; },
    setAttribute(key, value) { this.writes++; this.values[key] = value; },
  };
  const context = vm.createContext({
    document: {
      documentElement: {},
      querySelectorAll(selector) {
        return selector === '[data-i18n]' ? [marked] :
          selector === '[data-i18n-title]' ? [attribute] : [];
      },
    },
    fetch: async () => {
      requests++;
      return { ok, json: async () => ({ language: 'en', messages: {
        '发送': 'Send', '发送至 {0}': 'Send to {0}',
      } }) };
    },
  });
  vm.runInContext(fs.readFileSync('web/i18n.js', 'utf8') + '\nthis.subject = I18n;', context);
  return { subject: context.subject, marked, userContent, attribute,
    get requests() { return requests; }, set ok(value) { ok = value; } };
}

test('translates only marked UI, preserves user content and avoids repeated writes', async () => {
  const app = setup();
  assert.equal(await app.subject.load('en', 'zh-CN'), true);
  assert.equal(app.marked.textContent, 'Send');
  assert.equal(app.userContent.textContent, '发送');
  assert.equal(app.attribute.values.title, 'Send');
  app.subject.translate();
  assert.equal(app.attribute.writes, 1);
  assert.equal(await app.subject.load('en', 'zh-CN'), false);
  assert.equal(app.requests, 1);
  assert.equal(app.subject.language, 'en');
});

test('interpolates values without translating resource names or losing unknown text', async () => {
  const { subject } = setup();
  await subject.load('en', 'en');
  assert.equal(subject.t('发送至 {0}', ['发送']), 'Send to 发送');
  assert.equal(subject.t('发送至 {0}'), 'Send to {0}');
  assert.equal(subject.t('a file name.png'), 'a file name.png');
});

test('failed locale loads can be retried; system selection changes reload catalog', async () => {
  const app = setup();
  app.ok = false;
  await assert.rejects(app.subject.load('system', 'en'));
  app.ok = true;
  assert.equal(await app.subject.load('system', 'en'), true);
  assert.equal(await app.subject.load('system', 'zh-TW'), true);
  assert.equal(app.requests, 3);
});
