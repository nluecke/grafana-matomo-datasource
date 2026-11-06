import { test, expect } from '@grafana/plugin-e2e';

test('smoke: should render the query editor placeholder', async ({ panelEditPage, readProvisionedDataSource }) => {
  const ds = await readProvisionedDataSource({ fileName: 'datasources.yml' });
  await panelEditPage.datasource.set(ds.name);
  await expect(panelEditPage.getQueryEditorRow('A').getByText('Query editor not available yet')).toBeVisible();
});
