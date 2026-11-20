import { test, expect } from '@grafana/plugin-e2e';
import type { Locator } from '@playwright/test';

// Runs against the seeded dev stack (`make dev`, in CI a 7-day seed without GeoIP).

async function pick(row: Locator, name: string, option: string) {
  const input = row.getByRole('combobox', { name });
  await input.click();
  await input.fill(option);
  await row.page().getByRole('option', { name: option, exact: false }).first().click();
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
  await expect(panelEditPage.refreshPanel()).toBeOK();
  await expect(panelEditPage.panel.fieldNames).toContainText(['nb_visits', 'nb_actions']);
});

test('report query lists countries', async ({ panelEditPage }) => {
  const row = panelEditPage.getQueryEditorRow('A');
  await row.getByRole('radio', { name: 'Report' }).check({ force: true });
  await pick(row, 'Report', 'Country');
  await panelEditPage.setVisualization('Table');
  await expect(panelEditPage.refreshPanel()).toBeOK();
  await expect(panelEditPage.panel.fieldNames).toContainText(['label', 'nb_visits']);
});

test('evolution query shows a hint for rates', async ({ panelEditPage }) => {
  const row = panelEditPage.getQueryEditorRow('A');
  await row.getByRole('radio', { name: 'Evolution' }).check({ force: true });
  await pick(row, 'Metrics', 'Bounce Rate');
  await expect(row.getByText(/bounce_rate: values per period/)).toBeVisible();
  await expect(panelEditPage.refreshPanel()).toBeOK();
});

test('live query shows the minutes field', async ({ panelEditPage }) => {
  const row = panelEditPage.getQueryEditorRow('A');
  await row.getByRole('radio', { name: 'Live' }).check({ force: true });
  await expect(row.getByRole('combobox', { name: 'Report' })).toHaveCount(0);
  await expect(row.getByText('Minutes')).toBeVisible();
  await expect(panelEditPage.refreshPanel()).toBeOK();
});
