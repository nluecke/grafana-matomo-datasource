import React from 'react';
import { QueryEditorProps } from '@grafana/data';
import { Alert } from '@grafana/ui';

import { DataSource } from '../datasource';
import { MatomoDataSourceOptions, MatomoQuery } from '../types';

type Props = QueryEditorProps<DataSource, MatomoQuery, MatomoDataSourceOptions>;

/** Placeholder until the query types are implemented. */
export function QueryEditor(_: Props) {
  return (
    <Alert severity="info" title="Query editor not available yet">
      This development build only supports the data source configuration and health check.
    </Alert>
  );
}
