import { test, expect } from '@grafana/plugin-e2e';

// The provisioned datasource (provisioning/datasources/datasources.yml) points to the
// Matomo of the dev stack and gets its view token from .env, see `make dev`.
const PROVISIONED_UID = 'matomo-local';

test('smoke: should render config editor', async ({ createDataSourceConfigPage, readProvisionedDataSource, page }) => {
  const ds = await readProvisionedDataSource({ fileName: 'datasources.yml' });
  await createDataSourceConfigPage({ type: ds.type });
  await expect(page.getByRole('textbox', { name: 'URL' })).toBeVisible();
  await expect(page.getByPlaceholder('Matomo token_auth')).toBeVisible();
});

test('"Save & test" should be successful for the provisioned Matomo', async ({ gotoDataSourceConfigPage }) => {
  const configPage = await gotoDataSourceConfigPage(PROVISIONED_UID);
  await expect(configPage.saveAndTest()).toBeOK();
  await expect(configPage).toHaveAlert('success', { hasText: /Connected to Matomo \d+\.\d+/ });
});

test('"Save & test" should fail when the token is missing', async ({
  createDataSourceConfigPage,
  readProvisionedDataSource,
  page,
}) => {
  const ds = await readProvisionedDataSource({ fileName: 'datasources.yml' });
  const configPage = await createDataSourceConfigPage({ type: ds.type });
  await page.getByRole('textbox', { name: 'URL' }).fill('http://matomo/');
  await expect(configPage.saveAndTest()).not.toBeOK();
  await expect(configPage).toHaveAlert('error', { hasText: 'Token (token_auth) is missing' });
});

test('"Save & test" should reject a wrong token', async ({
  createDataSourceConfigPage,
  readProvisionedDataSource,
  page,
}) => {
  const ds = await readProvisionedDataSource({ fileName: 'datasources.yml' });
  const configPage = await createDataSourceConfigPage({ type: ds.type });
  await page.getByRole('textbox', { name: 'URL' }).fill('http://matomo/');
  await page.getByPlaceholder('Matomo token_auth').fill('ffffffffffffffffffffffffffffffff');
  await expect(configPage.saveAndTest()).not.toBeOK();
  await expect(configPage).toHaveAlert('error', { hasText: 'Matomo rejected the token (401)' });
});

test('"Save & test" should explain a URL that is not the Matomo root', async ({
  createDataSourceConfigPage,
  readProvisionedDataSource,
  page,
}) => {
  const ds = await readProvisionedDataSource({ fileName: 'datasources.yml' });
  const configPage = await createDataSourceConfigPage({ type: ds.type });
  await page.getByRole('textbox', { name: 'URL' }).fill('http://matomo/analytics/');
  await page.getByPlaceholder('Matomo token_auth').fill('ffffffffffffffffffffffffffffffff');
  await expect(configPage.saveAndTest()).not.toBeOK();
  await expect(configPage).toHaveAlert('error', { hasText: 'No Matomo found at this URL (404)' });
});
