import React from 'react';
import { act, render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';

import { QueryEditor, isNonAdditive } from './QueryEditor';
import type { DataSource } from '../datasource';
import { MatomoQuery, ReportOption } from '../types';

type Opt = { value: string; label?: string };

// jsdom renders no Combobox options (virtualised list), so stand-ins expose the options
// as a <select>. "__undefined" reproduces Grafana 13.3 calling onChange(undefined) when
// Enter is pressed without a matching option; "__null" is the clear button.
jest.mock('@grafana/ui', () => {
  const pick = (options: Opt[], v: string) =>
    v === '__undefined' ? undefined : v === '__null' ? null : options.find((o) => o.value === v);
  return {
    ...jest.requireActual('@grafana/ui'),
    Combobox: (props: { 'aria-label'?: string; options: Opt[]; onChange: (o: unknown) => void }) => (
      <select aria-label={props['aria-label']} onChange={(e) => props.onChange(pick(props.options, e.target.value))}>
        <option value="" />
        <option value="__undefined" />
        <option value="__null" />
        {props.options.map((o) => (
          <option key={o.value} value={o.value}>
            {o.label}
          </option>
        ))}
      </select>
    ),
    MultiCombobox: (props: { 'aria-label'?: string; options: Opt[]; onChange: (o: unknown) => void }) => (
      <select
        multiple
        aria-label={props['aria-label']}
        onChange={(e) =>
          props.onChange(
            Array.from(e.target.selectedOptions).map((o) => props.options.find((x) => x.value === o.value))
          )
        }
      >
        {props.options.map((o) => (
          <option key={o.value} value={o.value}>
            {o.label}
          </option>
        ))}
      </select>
    ),
  };
});

jest.mock('@grafana/runtime', () => ({
  ...jest.requireActual('@grafana/runtime'),
  getTemplateSrv: () => ({ getVariables: () => [{ name: 'site' }], replace: (s: string) => s }),
}));

const REPORTS: ReportOption[] = [
  {
    id: 'VisitsSummary_get',
    category: 'Visitors',
    name: 'Visits Summary',
    module: 'VisitsSummary',
    action: 'get',
    metrics: [
      { id: 'nb_visits', name: 'Visits' },
      { id: 'bounce_rate', name: 'Bounce Rate', type: 'percent' },
    ],
  },
  {
    id: 'UserCountry_getCountry',
    category: 'Visitors',
    name: 'Country',
    module: 'UserCountry',
    action: 'getCountry',
    dimension: 'Country',
    metrics: [{ id: 'nb_visits', name: 'Visits' }],
  },
  {
    id: 'Goals_get_idGoal--1',
    category: 'Goals',
    name: 'Checkout',
    module: 'Goals',
    action: 'get',
    parameters: { idGoal: 1 },
    metrics: [{ id: 'nb_conversions', name: 'Conversions' }],
  },
];

async function setup(query: Partial<MatomoQuery>) {
  const datasource = {
    defaultSiteId: 1,
    resolveSiteId: (id?: string) => (id && /^\d+$/.test(id) ? id : id ? '' : '1'),
    getSites: jest.fn(() =>
      Promise.resolve([{ id: 1, name: 'Demo Shop', timezone: 'Europe/Berlin', currency: 'EUR' }])
    ),
    getReports: jest.fn(() => Promise.resolve(REPORTS)),
    getSegments: jest.fn(() =>
      Promise.resolve({ saved: [{ segment: 'deviceType==smartphone', name: 'Mobile' }], dimensions: [] })
    ),
  } as unknown as DataSource;
  const onChange = jest.fn();
  const onRunQuery = jest.fn();
  render(
    <QueryEditor query={{ refId: 'A', ...query }} datasource={datasource} onChange={onChange} onRunQuery={onRunQuery} />
  );
  await act(async () => {});
  return { datasource, onChange, onRunQuery };
}

const optionLabels = (name: string) =>
  Array.from(
    ((screen.queryByRole('combobox', { name }) ?? screen.getByRole('listbox', { name })) as HTMLSelectElement).options
  )
    .map((o) => o.textContent)
    .filter(Boolean);

describe('QueryEditor', () => {
  it('loads reports for the default site and offers only reports without dimension for summary', async () => {
    const { datasource } = await setup({ queryType: 'summary' });
    await waitFor(() => expect(datasource.getReports).toHaveBeenCalledWith('1'));
    expect(optionLabels('Report')).toEqual(['Visits Summary', 'Checkout']);
  });

  it('offers reports with dimension for report and evolution', async () => {
    await setup({ queryType: 'report' });
    expect(optionLabels('Report')).toEqual(['Visits Summary', 'Country', 'Checkout']);
  });

  it('sets module, action and parameters when a report is chosen and resets metrics', async () => {
    const { onChange, onRunQuery } = await setup({ queryType: 'evolution', metrics: ['nb_visits'] });
    await userEvent.selectOptions(screen.getByRole('combobox', { name: 'Report' }), 'Goals_get_idGoal--1');
    expect(onChange).toHaveBeenLastCalledWith(
      expect.objectContaining({
        reportId: 'Goals_get_idGoal--1',
        module: 'Goals',
        action: 'get',
        parameters: { idGoal: 1 },
        metrics: [],
      })
    );
    expect(onRunQuery).toHaveBeenCalled();
  });

  it('offers the metrics of the selected report', async () => {
    await setup({ queryType: 'summary', module: 'VisitsSummary', action: 'get', reportId: 'VisitsSummary_get' });
    expect(optionLabels('Metrics')).toEqual(['Visits', 'Bounce Rate']);
  });

  it('keeps site, report and segment on onChange(undefined)', async () => {
    const { onChange } = await setup({ queryType: 'summary', siteId: '1', segment: 'deviceType==smartphone' });
    for (const name of ['Site', 'Report', 'Segment']) {
      await userEvent.selectOptions(screen.getByRole('combobox', { name }), '__undefined');
    }
    expect(onChange).not.toHaveBeenCalled();
  });

  it('clears the segment with the clear button', async () => {
    const { onChange } = await setup({ queryType: 'summary', segment: 'deviceType==smartphone' });
    await userEvent.selectOptions(screen.getByRole('combobox', { name: 'Segment' }), '__null');
    expect(onChange).toHaveBeenLastCalledWith(expect.objectContaining({ segment: '' }));
  });

  it('offers dashboard variables as sites', async () => {
    await setup({ queryType: 'summary' });
    expect(optionLabels('Site')).toEqual(['Demo Shop (1)', '$site']);
  });

  it('shows the uniques hint for summary and the non-additive hint for evolution', async () => {
    await setup({ queryType: 'summary', metrics: ['nb_uniq_visitors'] });
    expect(screen.getByText(/only available when the time range is a single day/)).toBeInTheDocument();
  });

  it('warns not to add up rates in an evolution', async () => {
    await setup({ queryType: 'evolution', metrics: ['nb_visits', 'bounce_rate'] });
    expect(screen.getByText(/bounce_rate: values per period/)).toBeInTheDocument();
  });

  it('shows minutes and live metrics for live', async () => {
    await setup({ queryType: 'live' });
    expect(screen.queryByRole('combobox', { name: 'Report' })).not.toBeInTheDocument();
    expect(optionLabels('Metrics')).toEqual(['Visits', 'Actions', 'Visitors', 'Converted visits']);
  });
});

describe('QueryEditor for visits and annotations', () => {
  it('offers visit columns, no metrics and warns about personal data', async () => {
    const { onChange } = await setup({ queryType: 'visits', columns: ['deviceType', 'visitIp', 'city'] });
    expect(screen.queryByRole('combobox', { name: 'Report' })).not.toBeInTheDocument();
    expect(screen.queryByRole('listbox', { name: 'Metrics' })).not.toBeInTheDocument();
    expect(optionLabels('Columns')).toContain('Entry page');
    expect(screen.getByText(/IP address, City identify or locate/)).toBeInTheDocument();

    await userEvent.selectOptions(screen.getByRole('listbox', { name: 'Columns' }), ['country']);
    expect(onChange).toHaveBeenLastCalledWith(expect.objectContaining({ columns: ['country'] }));
  });

  it('has no personal data warning for the default columns', async () => {
    await setup({ queryType: 'visits' });
    expect(screen.queryByText(/identify or locate/)).not.toBeInTheDocument();
  });

  it('resets the limit when the query type changes', async () => {
    const { onChange } = await setup({ queryType: 'report', limit: 500 });
    await userEvent.click(screen.getByRole('radio', { name: 'Visits' }));
    expect(onChange).toHaveBeenLastCalledWith(expect.objectContaining({ queryType: 'visits', limit: undefined }));
  });

  it('shows only site and "starred only" for annotations', async () => {
    const { onChange } = await setup({ queryType: 'annotations' });
    expect(screen.queryByRole('radio', { name: 'Summary' })).not.toBeInTheDocument();
    expect(screen.queryByRole('combobox', { name: 'Segment' })).not.toBeInTheDocument();
    expect(screen.queryByRole('listbox', { name: 'Metrics' })).not.toBeInTheDocument();
    expect(screen.getByRole('combobox', { name: 'Site' })).toBeInTheDocument();
    await userEvent.click(screen.getByRole('switch', { name: 'Starred only' }));
    expect(onChange).toHaveBeenLastCalledWith(expect.objectContaining({ starredOnly: true }));
  });
});

describe('isNonAdditive', () => {
  it.each([
    ['nb_visits', false],
    ['nb_actions', false],
    ['bounce_rate', true],
    ['avg_time_on_site', true],
    ['nb_actions_per_visit', true],
    ['nb_uniq_visitors', true],
    ['nb_users', true],
    ['max_actions', true],
  ])('%s → %s', (metric, want) => {
    expect(isNonAdditive(metric)).toBe(want);
  });
});
