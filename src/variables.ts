import { CustomVariableSupport, DataQueryRequest, DataQueryResponse } from '@grafana/data';
import { from, map, Observable } from 'rxjs';

import type { DataSource } from './datasource';
import { VariableQueryEditor } from './components/VariableQueryEditor';
import { MatomoDataSourceOptions, MatomoQuery, MatomoVariableQuery } from './types';

/** Older or empty variable queries may be a plain string; those list the sites. */
function toVariableQuery(q: unknown): MatomoVariableQuery {
  return typeof q === 'object' && q !== null ? (q as MatomoVariableQuery) : { refId: 'MatomoVariableQuery' };
}

export class MatomoVariableSupport extends CustomVariableSupport<
  DataSource,
  MatomoVariableQuery,
  MatomoQuery,
  MatomoDataSourceOptions
> {
  editor = VariableQueryEditor;

  constructor(private readonly datasource: DataSource) {
    super();
  }

  query(request: DataQueryRequest<MatomoVariableQuery>): Observable<DataQueryResponse> {
    return from(this.datasource.findVariableValues(toVariableQuery(request.targets[0]), request.scopedVars)).pipe(
      map((data) => ({ data }))
    );
  }
}
