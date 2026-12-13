import { test, expect } from '@playwright/test';

test('story page: 9 chapters, 87 algorithms, no errors, no sideways scroll', async ({ page }) => {
  const errors = [];
  page.on('pageerror', (e) => errors.push(e.message));
  page.on('console', (m) => m.type() === 'error' && errors.push(m.text()));
  await page.goto('/lab/');
  await expect(page.locator('section.chapter')).toHaveCount(9);
  await expect(page.locator('.card')).toHaveCount(87);
  await page.locator('#networking').scrollIntoViewIfNeeded();
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(overflow).toBe(0);
  expect(errors).toEqual([]);
});

test('reduced motion shows content with no movement', async ({ page }) => {
  await page.emulateMedia({ reducedMotion: 'reduce' });
  await page.goto('/lab/');
  const card = page.locator('.card').first();
  await expect(card).toHaveCSS('opacity', '1');
  await expect(card).toHaveCSS('transform', 'none');
});

test('playground runs real Go in the browser under the production CSP', async ({ page }) => {
  const errors = [];
  page.on('pageerror', (e) => errors.push(e.message));
  page.on('console', (m) => m.type() === 'error' && errors.push(m.text()));
  await page.goto('/lab/');
  await page.locator('#playground').scrollIntoViewIfNeeded();
  await page.selectOption('#pg-exp', 'swrr');
  await expect(page.locator('#pg-in')).toHaveValue(/api-a=5/);
  await page.click('#pg-run');
  await expect(page.locator('#pg-out')).toContainText('api-a → api-b → api-a → api-a → api-c → api-a → api-b → api-a', { timeout: 30000 });
  await page.selectOption('#pg-exp', 'merkle');
  await page.click('#pg-run');
  await expect(page.locator('#pg-out')).toContainText('verify tampered entry: false');
  expect(errors).toEqual([]);
});

test('a bad input is shown as an error, not a crash', async ({ page }) => {
  await page.goto('/lab/');
  await page.selectOption('#pg-exp', 'swrr');
  await page.fill('#pg-in', 'picks=-3');
  await page.click('#pg-run');
  await expect(page.locator('#pg-out')).toContainText('Error:', { timeout: 30000 });
});

test('lab and members placeholder load', async ({ page }) => {
  await page.goto('/lab/app/');
  await expect(page.locator('h1')).toContainText('SysAlgo Lab');
  const r = await page.goto('/lab/vip/');
  expect(r.status()).toBe(200);
  await expect(page.locator('h1')).toHaveText('Members area');
});
