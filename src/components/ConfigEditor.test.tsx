import React from 'react';
import { render, screen } from '@testing-library/react';
import { DataSourceSettings } from '@grafana/data';

import { checkUrl, ConfigEditor } from './ConfigEditor';
import { MatomoDataSourceOptions, MatomoSecureJsonData } from '../types';

function options(
  url: string,
  jsonData: MatomoDataSourceOptions = {}
): DataSourceSettings<MatomoDataSourceOptions, MatomoSecureJsonData> {
  // `database` is deprecated and unused by this plugin; omitted on purpose.
  return {
    id: 1,
    uid: 'x',
    orgId: 1,
    name: 'Matomo',
    type: 'nluecke-matomo-datasource',
    typeName: 'Matomo',
    typeLogoUrl: '',
    access: 'proxy',
    url,
    user: '',
    basicAuth: false,
    basicAuthUser: '',
    isDefault: false,
    jsonData,
    secureJsonFields: {},
    readOnly: false,
    withCredentials: false,
  } as DataSourceSettings<MatomoDataSourceOptions, MatomoSecureJsonData>;
}

describe('checkUrl', () => {
  it.each(['https://example.matomo.cloud/', 'https://example.org/analytics/index.php', 'http://localhost:8080', ''])(
    'accepts %s',
    (u) => {
      expect(checkUrl(u)).toBeUndefined();
    }
  );

  it.each([
    ['example.org', 'scheme'],
    ['ftp://example.org/', 'scheme'],
    ['https://user:pw@example.org/', 'credentials'],
    ['https://example.org/index.php?module=API', 'query'],
    ['https://example.org/?', 'query'],
    ['https://example.org/#x', 'query'],
  ])('rejects %s', (u, problem) => {
    expect(checkUrl(u)).toBe(problem);
  });
});

describe('ConfigEditor', () => {
  it('renders the connection and token fields', () => {
    render(<ConfigEditor options={options('')} onOptionsChange={jest.fn()} />);
    expect(screen.getByLabelText('URL')).toBeInTheDocument();
    expect(screen.getByLabelText('Token')).toBeInTheDocument();
    expect(screen.getByLabelText('Default site ID')).toBeInTheDocument();
  });

  it('flags credentials in the URL', () => {
    render(<ConfigEditor options={options('https://u:p@example.org/')} onOptionsChange={jest.fn()} />);
    expect(screen.getByText(/Must not contain a user name or password/)).toBeInTheDocument();
  });

  it('flags an invalid default site', () => {
    render(
      <ConfigEditor options={options('https://example.org/', { defaultSiteId: 0 })} onOptionsChange={jest.fn()} />
    );
    expect(screen.getByText('Must be a positive number')).toBeInTheDocument();
  });
});
