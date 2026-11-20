import { test, expect } from '@grafana/plugin-e2e';
import type { Locator, Page } from '@playwright/test';

// Runs against the seeded dev stack (`make dev`, in CI a 7-day seed without GeoIP).

async function pick(row: Locator, name: string, option: string) {
  const input = row.getByRole('combobox', { name });
  await input.click();
  await input.fill(option);
  await row.page().getByRole('option', { name: option, exact: false }).first().click();
}

// Editor changes run the query themselves. Clicking refresh while that query is running
// would hit the cancel button, so wait for the response of the change instead.
async function expectQueryOK(page: Page, action: () => Promise<void>) {
  const response = page.waitForResponse((r) => r.url().includes('/api/ds/query'));
  await action();
  expect((await response).ok()).toBe(true);
}

test.beforeEach(async ({ panelEditPage, readProvisionedDataSource }) => {
  const ds = await readProvisionedDataSource({ fileName: 'datasources.yml' });
  await panelEditPage.datasource.set(ds.name);
  await panelEditPage.timeRange.set({ from: 'now-30d', to: 'now' });
});

test('default query returns the visits summary', async ({ panelEditPage }) => {
  const row = panelEditPage.getQueryEditorRow('A');
  await expect(row.getByRole('combobox', { name: 'Site' })).toHaveValue(/\(1\)/);
  await expect(row.getByRole('combobox', { name: 'Report' })).toHaveValue('Visits Summary');
  await panelEditPage.setVisualization('Table');
  // The panel runs the default query on its own; refreshing could cancel it.
  await expect(panelEditPage.panel.fieldNames).toContainText(['nb_visits', 'nb_actions']);
});

test('report query lists countries', async ({ panelEditPage }) => {
  const row = panelEditPage.getQueryEditorRow('A');
  await panelEditPage.setVisualization('Table');
  await row.getByRole('radio', { name: 'Report' }).check({ force: true });
  await expectQueryOK(row.page(), () => pick(row, 'Report', 'Country'));
  await expect(panelEditPage.panel.fieldNames).toContainText(['label', 'nb_visits']);
});

test('evolution query shows a hint for rates', async ({ panelEditPage }) => {
  const row = panelEditPage.getQueryEditorRow('A');
  await row.getByRole('radio', { name: 'Evolution' }).check({ force: true });
  await expectQueryOK(row.page(), () => pick(row, 'Metrics', 'Bounce Rate'));
  await expect(row.getByText(/bounce_rate: values per period/)).toBeVisible();
});

test('live query shows the minutes field', async ({ panelEditPage }) => {
  const row = panelEditPage.getQueryEditorRow('A');
  await expectQueryOK(row.page(), () => row.getByRole('radio', { name: 'Live' }).check({ force: true }));
  await expect(row.getByRole('combobox', { name: 'Report' })).toHaveCount(0);
  await expect(row.getByText('Minutes')).toBeVisible();
});

test('visits query shows the visit log without personal data', async ({ panelEditPage }) => {
  const row = panelEditPage.getQueryEditorRow('A');
  await panelEditPage.setVisualization('Table');
  await expectQueryOK(row.page(), () => row.getByRole('radio', { name: 'Visits' }).check({ force: true }));
  await expect(row.getByRole('combobox', { name: 'Columns' })).toBeVisible();
  await expect(panelEditPage.panel.fieldNames).toContainText(['Time', 'Duration', 'Actions']);
  await expect(panelEditPage.panel.fieldNames).not.toContainText(['IP address']);
});
