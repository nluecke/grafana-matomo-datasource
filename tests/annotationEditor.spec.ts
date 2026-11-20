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
  await expect(annotationEditPage.runQuery()).toBeOK();
  // The switch runs the query itself; running it again meanwhile could cancel that run.
  const starred = page.getByRole('switch', { name: 'Starred only' });
  await starred.click({ force: true });
  await expect(starred).toBeChecked();
});
