import { DataSourceInstanceSettings } from '@grafana/data';

import { DataSource, formatSegmentValue, interpolateSegment } from './datasource';
import { MatomoDataSourceOptions } from './types';

const VARS: Record<string, string | string[]> = {
  site: '2',
  country: ['de', 'at'],
  saved: 'deviceType==smartphone;countryCode==de',
};

// Minimal template service: replaces $name / ${name} / ${name:raw} with the variable value.
function replace(target: string, _scoped?: unknown, format?: (v: string | string[]) => string): string {
  return target.replace(/\$(\w+)|\$\{(\w+)(?::\w+)?\}/g, (m, a, b) => {
    const v = VARS[a ?? b];
    if (v === undefined) {
      return m;
    }
    return format ? format(v) : Array.isArray(v) ? v.join(',') : v;
  });
}

jest.mock('@grafana/runtime', () => ({
  ...jest.requireActual('@grafana/runtime'),
  getTemplateSrv: () => ({ replace, getVariables: () => [] }),
}));

describe('formatSegmentValue', () => {
  it('URL-encodes values so they cannot break out of the segment condition', () => {
    expect(formatSegmentValue('/products?a=1;b')).toBe('%2Fproducts%3Fa%3D1%3Bb');
    expect(formatSegmentValue('de')).toBe('de');
  });

  it('joins several values with a comma', () => {
    expect(formatSegmentValue(['de', 'at,ch'])).toBe('de,at%2Cch');
  });
});

describe('interpolateSegment', () => {
  const run = (s: string) => interpolateSegment(s, (t, f) => replace(t, undefined, f));

  it('takes a segment that is only a variable as a complete definition', () => {
    expect(run('$saved')).toBe('deviceType==smartphone;countryCode==de');
    expect(run(' ${saved} ')).toBe('deviceType==smartphone;countryCode==de');
  });

  it('encodes variables inside a definition', () => {
    expect(run('countryCode==$country;deviceType==smartphone')).toBe('countryCode==de,at;deviceType==smartphone');
    expect(run('pageUrl=@$saved')).toBe('pageUrl=@deviceType%3D%3Dsmartphone%3BcountryCode%3D%3Dde');
  });
});

describe('findVariableValues', () => {
  function datasource() {
    const ds = new DataSource({
      jsonData: { defaultSiteId: 1 },
    } as unknown as DataSourceInstanceSettings<MatomoDataSourceOptions>);
    const getResource = jest.fn((path: string) => {
      switch (path) {
        case 'sites':
          return Promise.resolve([{ id: 1, name: 'Demo Shop', timezone: 'UTC', currency: 'EUR' }]);
        case 'matomo-url':
          return Promise.resolve({ url: 'https://example.matomo.cloud/' });
        case 'segments':
          return Promise.resolve({ saved: [{ name: 'Mobile', segment: 'deviceType==smartphone' }], dimensions: [] });
        default:
          return Promise.resolve(['de', 'at']);
      }
    });
    ds.getResource = getResource as unknown as DataSource['getResource'];
    return { ds, getResource };
  }

  it('returns the Matomo URL of the data source', async () => {
    const { ds, getResource } = datasource();
    expect(await ds.findVariableValues({ refId: 'A', type: 'matomoUrl' })).toEqual([
      { text: 'https://example.matomo.cloud/', value: 'https://example.matomo.cloud/' },
    ]);
    expect(getResource).toHaveBeenCalledWith('matomo-url');
  });

  it('lists sites with the id as value', async () => {
    const { ds } = datasource();
    expect(await ds.findVariableValues({ refId: 'A' })).toEqual([{ text: 'Demo Shop', value: '1' }]);
  });

  it('lists saved segments of the resolved site', async () => {
    const { ds, getResource } = datasource();
    const values = await ds.findVariableValues({ refId: 'A', type: 'segments', siteId: '$site' });
    expect(values).toEqual([{ text: 'Mobile', value: 'deviceType==smartphone' }]);
    expect(getResource).toHaveBeenCalledWith('segments', { siteId: '2' });
  });

  it('lists values of a dimension on the default site', async () => {
    const { ds, getResource } = datasource();
    const values = await ds.findVariableValues({ refId: 'A', type: 'segmentValues', segment: 'countryCode' });
    expect(values.map((v) => v.value)).toEqual(['de', 'at']);
    expect(getResource).toHaveBeenCalledWith('segment-values', { siteId: '1', segment: 'countryCode' });
  });

  it('returns nothing without a dimension or with an unresolved site', async () => {
    const { ds, getResource } = datasource();
    expect(await ds.findVariableValues({ refId: 'A', type: 'segmentValues' })).toEqual([]);
    expect(await ds.findVariableValues({ refId: 'A', type: 'segments', siteId: '$unknown' })).toEqual([]);
    expect(getResource).not.toHaveBeenCalled();
  });
});

describe('annotations', () => {
  const ds = new DataSource({
    jsonData: { defaultSiteId: 1 },
  } as unknown as DataSourceInstanceSettings<MatomoDataSourceOptions>);

  it('runs annotation queries as the annotations query type', () => {
    expect(ds.annotations?.getDefaultQuery?.()).toEqual({ queryType: 'annotations' });
    const q = ds.annotations?.prepareQuery?.({
      name: 'Matomo',
      enable: true,
      iconColor: 'red',
      target: { refId: 'A', siteId: '$site', starredOnly: true },
    });
    expect(q).toEqual({ refId: 'A', siteId: '$site', starredOnly: true, queryType: 'annotations' });
  });
});
