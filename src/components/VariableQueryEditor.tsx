import React, { useEffect, useMemo, useRef, useState } from 'react';
import { QueryEditorProps } from '@grafana/data';
import { getTemplateSrv } from '@grafana/runtime';
import { Alert, Combobox, ComboboxOption, InlineField, RadioButtonGroup, Stack } from '@grafana/ui';

import type { DataSource } from '../datasource';
import {
  MatomoDataSourceOptions,
  MatomoQuery,
  MatomoVariableQuery,
  SegmentOption,
  SiteOption,
  VariableQueryType,
} from '../types';

type Props = QueryEditorProps<DataSource, MatomoQuery, MatomoDataSourceOptions, MatomoVariableQuery>;

const LABEL_WIDTH = 14;

const TYPES: Array<{ label: string; value: VariableQueryType; description: string }> = [
  { label: 'Sites', value: 'sites', description: 'Sites the token can view; value = site id' },
  { label: 'Saved segments', value: 'segments', description: "Segments from Matomo's segment editor" },
  { label: 'Segment values', value: 'segmentValues', description: 'Values of a dimension, e.g. countries' },
  { label: 'Matomo URL', value: 'matomoUrl', description: 'Root URL of this data source, e.g. for panel links' },
];

function errorText(e: unknown): string {
  const err = e as { data?: { error?: string; message?: string }; message?: string };
  return err?.data?.error ?? err?.data?.message ?? err?.message ?? 'Request failed';
}

export function VariableQueryEditor({ query: rawQuery, onChange, datasource }: Props) {
  // A new query variable starts with an empty (string) query, which Grafana does not run.
  const query = useMemo<MatomoVariableQuery>(
    () => (typeof rawQuery === 'object' && rawQuery !== null ? rawQuery : { refId: 'MatomoVariableQuery' }),
    [rawQuery]
  );
  const type: VariableQueryType = query.type ?? 'sites';
  useEffect(() => {
    if (!query.type) {
      onChange({ ...query, type: 'sites' });
    }
  }, [query, onChange]);
  const siteId = datasource.resolveSiteId(query.siteId);

  const [sites, setSites] = useState<SiteOption[]>([]);
  const [dimensions, setDimensions] = useState<Record<string, SegmentOption[]>>({});
  const [error, setError] = useState<string>();

  useEffect(() => {
    datasource
      .getSites()
      .then(setSites)
      .catch((e) => setError(errorText(e)));
  }, [datasource]);

  const requested = useRef(new Set<string>());
  useEffect(() => {
    if (type !== 'segmentValues' || !siteId || requested.current.has(siteId)) {
      return;
    }
    requested.current.add(siteId);
    datasource
      .getSegments(siteId)
      .then((s) => setDimensions((d) => ({ ...d, [siteId]: s.dimensions })))
      .catch((e) => setError(errorText(e)));
  }, [datasource, siteId, type]);

  const update = (patch: Partial<MatomoVariableQuery>) => onChange({ ...query, ...patch });

  const variables = useMemo<Array<ComboboxOption<string>>>(
    () =>
      getTemplateSrv()
        .getVariables()
        .map((v) => ({ label: `$${v.name}`, value: `$${v.name}`, group: 'Variables' })),
    []
  );

  const siteOptions = useMemo<Array<ComboboxOption<string>>>(
    () => [
      ...sites.map((s) => ({ label: `${s.name} (${s.id})`, value: String(s.id), description: s.timezone })),
      ...variables,
    ],
    [sites, variables]
  );

  const dimensionOptions = useMemo<Array<ComboboxOption<string>>>(
    () =>
      (siteId ? (dimensions[siteId] ?? []) : []).map((d) => ({
        label: d.name,
        value: d.segment,
        description: d.segment,
        group: d.category,
      })),
    [dimensions, siteId]
  );

  return (
    <Stack direction="column" gap={1}>
      <InlineField label="Values" labelWidth={LABEL_WIDTH}>
        <RadioButtonGroup<VariableQueryType> options={TYPES} value={type} onChange={(v) => update({ type: v })} />
      </InlineField>

      {(type === 'segments' || type === 'segmentValues') && (
        <InlineField label="Site" labelWidth={LABEL_WIDTH} tooltip="Matomo site, or another variable">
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
      )}

      {type === 'segmentValues' && (
        <InlineField
          label="Dimension"
          labelWidth={LABEL_WIDTH}
          tooltip="Segment dimension whose values Matomo suggests (at most 30 values seen in the last 60 days)"
        >
          <Combobox<string>
            aria-label="Dimension"
            width={60}
            options={dimensionOptions}
            value={query.segment || null}
            createCustomValue
            placeholder="e.g. countryCode"
            onChange={(opt) => {
              if (opt) {
                update({ segment: opt.value });
              }
            }}
          />
        </InlineField>
      )}

      {error && (
        <Alert severity="error" title="Matomo">
          {error}
        </Alert>
      )}
    </Stack>
  );
}
