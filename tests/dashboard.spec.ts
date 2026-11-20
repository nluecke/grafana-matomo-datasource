import { test, expect } from '@grafana/plugin-e2e';

// The bundled dashboard (src/dashboards) is provisioned from the plugin directory.
test('Matomo Overview dashboard loads without panel errors', async ({ gotoDashboardPage, page }) => {
  const dashboardPage = await gotoDashboardPage({
    uid: 'matomo-overview',
    queryParams: new URLSearchParams({ from: 'now-7d', to: 'now' }),
  });
  await expect(dashboardPage.getPanelByTitle('Channels').data).toContainText(['Direct Entry']);
  await expect(dashboardPage.getPanelByTitle('Visits').locator).toContainText(/\d/);
  await expect(page.getByTestId('data-testid Panel status error')).toHaveCount(0);
});
