import { test, expect } from '@grafana/plugin-e2e';

// Runs against the seeded dev stack (`make dev`, in CI a 7-day seed without GeoIP).

test.beforeEach(async ({ variableEditPage, readProvisionedDataSource }) => {
  const ds = await readProvisionedDataSource({ fileName: 'datasources.yml' });
  await variableEditPage.setVariableType('Query');
  await variableEditPage.datasource.set(ds.name);
});

test('lists the sites the token can view', async ({ variableEditPage }) => {
  await variableEditPage.runQuery();
  await expect(variableEditPage).toDisplayPreviews(['Demo Shop', 'Docs Portal']);
});

test('lists the values of a segment dimension', async ({ variableEditPage, page }) => {
  await page.getByRole('radio', { name: 'Segment values' }).check({ force: true });
  const dimension = page.getByRole('combobox', { name: 'Dimension' });
  await dimension.click();
  await dimension.fill('deviceType');
  await page
    .getByRole('option', { name: /deviceType/ })
    .first()
    .click();
  await variableEditPage.runQuery();
  await expect(variableEditPage).toDisplayPreviews(['desktop', 'smartphone']);
});
