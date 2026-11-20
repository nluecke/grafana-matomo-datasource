import React, { useEffect, useMemo, useRef, useState } from 'react';
import { QueryEditorProps } from '@grafana/data';
import { getTemplateSrv } from '@grafana/runtime';
import {
  Alert,
  Combobox,
  ComboboxOption,
  InlineField,
  InlineSwitch,
  Input,
  MultiCombobox,
  RadioButtonGroup,
  Stack,
  Text,
} from '@grafana/ui';

import type { DataSource } from '../datasource';
import {
  DEFAULT_EVOLUTION_ROWS,
  DEFAULT_LIVE_MINUTES,
  DEFAULT_QUERY,
  DEFAULT_REPORT_LIMIT,
  DEFAULT_VISITS_LIMIT,
  EvolutionPeriod,
  MAX_VISITS_LIMIT,
  MatomoDataSourceOptions,
  MatomoQuery,
  QueryType,
  ReportOption,
  SegmentsResponse,
  SiteOption,
  VISIT_COLUMNS,
} from '../types';

type Props = QueryEditorProps<DataSource, MatomoQuery, MatomoDataSourceOptions>;

const LABEL_WIDTH = 14;

const QUERY_TYPES: Array<{ label: string; value: QueryType; description: string }> = [
  { label: 'Summary', value: 'summary', description: 'Totals of the time range (stat panels, alerting)' },
  { label: 'Evolution', value: 'evolution', description: 'Metrics per day, week or month as time series' },
  { label: 'Report', value: 'report', description: 'Table of a report with dimension (pages, countries, …)' },
  { label: 'Live', value: 'live', description: 'Visits and actions of the last minutes' },
  { label: 'Visits', value: 'visits', description: 'Visit log of the time range as a table' },
];

const VISIT_COLUMN_OPTIONS: Array<ComboboxOption<string>> = VISIT_COLUMNS.map((c) => ({
  label: c.name,
  value: c.id,
  group: c.personal ? 'Personal data' : c.actions ? 'Pages (slower)' : c.default ? 'Default' : 'More',
  description: c.personal ? 'Identifies or locates a visitor' : undefined,
}));

const PERSONAL_COLUMNS = new Set(VISIT_COLUMNS.filter((c) => c.personal).map((c) => c.id));

const PERIODS: Array<{ label: string; value: EvolutionPeriod }> = [
  { label: 'Auto', value: 'auto' },
  { label: 'Day', value: 'day' },
  { label: 'Week', value: 'week' },
  { label: 'Month', value: 'month' },
];

const LIVE_METRICS: Array<ComboboxOption<string>> = [
  { label: 'Visits', value: 'visits' },
  { label: 'Actions', value: 'actions' },
  { label: 'Visitors', value: 'visitors' },
  { label: 'Converted visits', value: 'visitsConverted' },
];

const UNIQUE_METRICS = ['nb_uniq_visitors', 'nb_users'];

/** Ratios, averages and distinct counts: never add them up across periods. */
export function isNonAdditive(metric: string): boolean {
  return (
    metric.includes('rate') ||
    metric.startsWith('avg_') ||
    metric.includes('_per_') ||
    metric.includes('uniq') ||
    metric === 'nb_users' ||
    metric.startsWith('max_')
  );
}

function variableOptions(): Array<ComboboxOption<string>> {
  return getTemplateSrv()
    .getVariables()
    .map((v) => ({ label: `$${v.name}`, value: `$${v.name}`, group: 'Variables' }));
}

interface SiteMeta {
  reports?: ReportOption[];
  segments?: SegmentsResponse;
  error?: string;
}

function errorText(e: unknown): string {
  const err = e as { data?: { error?: string; message?: string }; message?: string };
  return err?.data?.error ?? err?.data?.message ?? err?.message ?? 'Request failed';
}

export function QueryEditor({ query, onChange, onRunQuery, datasource }: Props) {
  const queryType: QueryType = query.queryType ?? 'summary';
  const siteId = datasource.resolveSiteId(query.siteId);
  // Grafana does not apply getDefaultQuery to every new query (e.g. the first query of a
  // new panel); the backend then queries VisitsSummary.get, so show that.
  const reportModule = query.module || DEFAULT_QUERY.module;
  const reportAction = query.module ? query.action : DEFAULT_QUERY.action;
  const reportId = query.module ? query.reportId : DEFAULT_QUERY.reportId;

  const [sites, setSites] = useState<SiteOption[]>([]);
  const [sitesError, setSitesError] = useState<string>();
  // Metadata per site id; the current site's entry is derived below.
  const [meta, setMeta] = useState<Record<string, SiteMeta>>({});

  useEffect(() => {
    datasource
      .getSites()
      .then(setSites)
      .catch((e) => setSitesError(errorText(e)));
  }, [datasource]);

  // Sites whose metadata was requested; results are stored per site id, so a late
  // answer for a previously selected site is harmless.
  const requested = useRef(new Set<string>());
  useEffect(() => {
    if (!siteId || requested.current.has(siteId)) {
      return;
    }
    requested.current.add(siteId);
    const store = (patch: SiteMeta) => setMeta((m) => ({ ...m, [siteId]: { ...m[siteId], ...patch } }));
    datasource
      .getReports(siteId)
      .then((reports) => store({ reports }))
      .catch((e) => store({ reports: [], error: errorText(e) }));
    datasource
      .getSegments(siteId)
      .then((segments) => store({ segments }))
      .catch(() => store({ segments: { saved: [], dimensions: [] } }));
  }, [datasource, siteId]);

  const reports = siteId ? meta[siteId]?.reports : undefined;
  const segments = siteId ? meta[siteId]?.segments : undefined;
  const error = sitesError ?? (siteId ? meta[siteId]?.error : undefined);

  const update = (patch: Partial<MatomoQuery>, run = true) => {
    onChange({ ...query, ...patch });
    if (run) {
      onRunQuery();
    }
  };

  const siteOptions = useMemo<Array<ComboboxOption<string>>>(
    () => [
      ...sites.map((s) => ({ label: `${s.name} (${s.id})`, value: String(s.id), description: s.timezone })),
      ...variableOptions(),
    ],
    [sites]
  );

  const report = useMemo(
    () =>
      reports?.find((r) => r.id === reportId) ??
      reports?.find(
        (r) =>
          r.module === reportModule &&
          r.action === reportAction &&
          JSON.stringify(r.parameters ?? {}) === JSON.stringify(query.parameters ?? {})
      ),
    [reports, reportId, reportModule, reportAction, query.parameters]
  );

  const reportOptions = useMemo<Array<ComboboxOption<string>>>(() => {
    const list = (reports ?? []).filter((r) => queryType !== 'summary' || !r.dimension);
    const opts = list.map((r) => ({
      label: r.name,
      value: r.id,
      group: r.category,
      description: r.dimension ? `By ${r.dimension}` : `${r.module}.${r.action}`,
    }));
    if (reportModule && reportAction && !report) {
      // Saved query whose report is not offered (other site, disabled plugin).
      opts.unshift({
        label: `${reportModule}.${reportAction}`,
        value: reportId ?? `${reportModule}.${reportAction}`,
        group: 'Current',
        description: 'Not available for this site',
      });
    }
    return opts;
  }, [reports, queryType, reportModule, reportAction, reportId, report]);

  const metricOptions = useMemo<Array<ComboboxOption<string>>>(() => {
    if (queryType === 'live') {
      return LIVE_METRICS;
    }
    return (report?.metrics ?? []).map((m) => ({
      label: m.name || m.id,
      value: m.id,
      description: m.description ? `${m.id} – ${m.description}` : m.id,
    }));
  }, [report, queryType]);

  const segmentOptions = useMemo<Array<ComboboxOption<string>>>(
    () => [
      ...(segments?.saved ?? []).map((s) => ({
        label: s.name,
        value: s.segment,
        description: s.segment,
        group: 'Saved',
      })),
    ],
    [segments]
  );

  const metrics = query.metrics ?? [];
  const hasUniques = metrics.some((m) => UNIQUE_METRICS.includes(m)) || (metrics.length === 0 && queryType !== 'live');
  const nonAdditive = metrics.filter(isNonAdditive);
  const reportTypes: QueryType[] = ['summary', 'evolution', 'report'];
  const columns = query.columns ?? [];
  const personal = columns.filter((c) => PERSONAL_COLUMNS.has(c));

  return (
    <Stack direction="column" gap={1}>
      {queryType !== 'annotations' && (
        <InlineField label="Query type" labelWidth={LABEL_WIDTH}>
          <RadioButtonGroup<QueryType>
            options={QUERY_TYPES}
            value={queryType}
            // Rows, series and visits limits mean different things; start with the default.
            onChange={(v) => update({ queryType: v, limit: undefined })}
          />
        </InlineField>
      )}

      <InlineField label="Site" labelWidth={LABEL_WIDTH} tooltip="Matomo site, or a dashboard variable">
        <Combobox<string>
          aria-label="Site"
          width={40}
          options={siteOptions}
          value={query.siteId ?? (datasource.defaultSiteId ? String(datasource.defaultSiteId) : null)}
          createCustomValue
          placeholder="Select a site"
          onChange={(opt) => {
            if (opt) {
              update({ siteId: opt.value });
            }
          }}
        />
      </InlineField>

      {reportTypes.includes(queryType) && (
        <InlineField label="Report" labelWidth={LABEL_WIDTH} tooltip="Reports as offered by this Matomo site">
          <Combobox<string>
            aria-label="Report"
            width={60}
            options={reportOptions}
            value={
              report?.id ?? (reportModule && reportAction ? (reportId ?? `${reportModule}.${reportAction}`) : null)
            }
            loading={!!siteId && reports === undefined && !error}
            placeholder={siteId ? 'Select a report' : 'Select a site first'}
            onChange={(opt) => {
              const r = reports?.find((x) => x.id === opt?.value);
              if (r) {
                update({ reportId: r.id, module: r.module, action: r.action, parameters: r.parameters, metrics: [] });
              }
            }}
          />
        </InlineField>
      )}

      {(reportTypes.includes(queryType) || queryType === 'live') && (
        <InlineField label="Metrics" labelWidth={LABEL_WIDTH} tooltip="Empty = all metrics of the report">
          <MultiCombobox<string>
            width="auto"
            minWidth={40}
            maxWidth={100}
            aria-label="Metrics"
            options={metricOptions}
            value={metrics}
            placeholder="All metrics"
            onChange={(opts) => {
              if (opts) {
                update({ metrics: opts.map((o) => o.value) });
              }
            }}
          />
        </InlineField>
      )}

      {queryType === 'visits' && (
        <>
          <InlineField
            label="Columns"
            labelWidth={LABEL_WIDTH}
            tooltip="Empty = default columns without personal data. Page columns need the page views of each visit and are slower."
          >
            <MultiCombobox<string>
              width="auto"
              minWidth={40}
              maxWidth={100}
              aria-label="Columns"
              options={VISIT_COLUMN_OPTIONS}
              value={columns}
              placeholder="Default columns"
              onChange={(opts) => {
                if (opts) {
                  update({ columns: opts.map((o) => o.value) });
                }
              }}
            />
          </InlineField>
          <InlineField
            label="Visits"
            labelWidth={LABEL_WIDTH}
            tooltip={`Most recent visits of the time range (max ${MAX_VISITS_LIMIT}); large values are slow on big sites and Matomo Cloud`}
          >
            <Input
              key="visits-limit"
              type="number"
              width={10}
              min={1}
              max={MAX_VISITS_LIMIT}
              defaultValue={query.limit ?? DEFAULT_VISITS_LIMIT}
              onBlur={(e) => {
                const n = parseInt(e.currentTarget.value, 10);
                update({ limit: Number.isFinite(n) && n > 0 ? Math.min(n, MAX_VISITS_LIMIT) : undefined });
              }}
            />
          </InlineField>
        </>
      )}

      {queryType === 'annotations' && (
        <InlineField label="Starred only" labelWidth={LABEL_WIDTH} tooltip="Only annotations starred in Matomo">
          <InlineSwitch
            aria-label="Starred only"
            value={!!query.starredOnly}
            onChange={(e) => update({ starredOnly: e.currentTarget.checked })}
          />
        </InlineField>
      )}

      {queryType !== 'annotations' && (
        <InlineField
          label="Segment"
          labelWidth={LABEL_WIDTH}
          tooltip="Saved segment or a Matomo segment definition, e.g. deviceType==smartphone;countryCode==de. Variables are URL-encoded."
        >
          <Combobox<string>
            aria-label="Segment"
            width={60}
            options={segmentOptions}
            value={query.segment || null}
            createCustomValue
            isClearable
            placeholder="All visits"
            onChange={(opt) => {
              // undefined: Enter without a matching option (Grafana 13.3) – keep the value;
              // null: cleared by the user.
              if (opt !== undefined) {
                update({ segment: opt?.value ?? '' });
              }
            }}
          />
        </InlineField>
      )}

      {(queryType === 'report' || queryType === 'evolution') && (
        <Stack direction="row" gap={1}>
          <InlineField
            label={queryType === 'report' ? 'Rows' : 'Series'}
            labelWidth={LABEL_WIDTH}
            tooltip={
              queryType === 'report'
                ? 'Number of rows (filter_limit)'
                : 'For reports with a dimension: one series per top value'
            }
          >
            <Input
              key={queryType}
              type="number"
              width={10}
              min={1}
              defaultValue={query.limit ?? (queryType === 'report' ? DEFAULT_REPORT_LIMIT : DEFAULT_EVOLUTION_ROWS)}
              onBlur={(e) => {
                const n = parseInt(e.currentTarget.value, 10);
                update({ limit: Number.isFinite(n) && n > 0 ? n : undefined });
              }}
            />
          </InlineField>
          <InlineField label="Flat" tooltip="Flatten hierarchical reports such as page URLs">
            <InlineSwitch value={!!query.flat} onChange={(e) => update({ flat: e.currentTarget.checked })} />
          </InlineField>
          {queryType === 'evolution' && (
            <InlineField label="Period" tooltip="Auto follows the panel interval; Matomo's smallest period is a day">
              <RadioButtonGroup<EvolutionPeriod>
                options={PERIODS}
                value={query.period ?? 'auto'}
                onChange={(v) => update({ period: v })}
              />
            </InlineField>
          )}
        </Stack>
      )}

      {queryType === 'live' && (
        <InlineField label="Minutes" labelWidth={LABEL_WIDTH} tooltip="Look back this many minutes (max 2880)">
          <Input
            type="number"
            width={10}
            min={1}
            max={2880}
            defaultValue={query.lastMinutes ?? DEFAULT_LIVE_MINUTES}
            onBlur={(e) => {
              const n = parseInt(e.currentTarget.value, 10);
              update({ lastMinutes: Number.isFinite(n) && n > 0 ? n : undefined });
            }}
          />
        </InlineField>
      )}

      {(queryType === 'summary' || queryType === 'report') && hasUniques && (
        <Text color="secondary" variant="bodySmall">
          Unique visitors and users are only available when the time range is a single day, a calendar week or a
          calendar month (also &ldquo;This week&rdquo; and &ldquo;This month&rdquo; up to today); Matomo does not
          compute them for other ranges.
        </Text>
      )}
      {queryType === 'evolution' && nonAdditive.length > 0 && (
        <Text color="secondary" variant="bodySmall">
          {nonAdditive.join(', ')}: values per period. Do not add them up across periods; use the Summary query type for
          totals of the time range.
        </Text>
      )}
      {personal.length > 0 && (
        <Alert severity="warning" title="Personal data">
          {personal.map((c) => VISIT_COLUMNS.find((v) => v.id === c)?.name ?? c).join(', ')} identify or locate
          visitors. Show them only where this is allowed (e.g. GDPR) and the dashboard is not shared widely.
        </Alert>
      )}
      {error && (
        <Alert severity="error" title="Matomo">
          {error}
        </Alert>
      )}
    </Stack>
  );
}
