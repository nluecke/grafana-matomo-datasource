import { test, expect } from '@grafana/plugin-e2e';

test('annotation query runs with site and "starred only"', async ({
  annotationEditPage,
  readProvisionedDataSource,
  page,
}) => {
  const ds = await readProvisionedDataSource({ fileName: 'datasources.yml' });
  await annotationEditPage.datasource.set(ds.name);
  await expect(page.getByRole('combobox', { name: 'Site' })).toBeVisible();
  await expect(page.getByRole('radio', { name: 'Summary' })).toHaveCount(0);
  await page.getByRole('switch', { name: 'Starred only' }).click({ force: true });
  await expect(annotationEditPage.runQuery()).toBeOK();
});
