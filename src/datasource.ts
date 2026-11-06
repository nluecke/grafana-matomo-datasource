import { CoreApp, DataSourceInstanceSettings, ScopedVars } from '@grafana/data';
import { DataSourceWithBackend, getTemplateSrv } from '@grafana/runtime';

import { DEFAULT_QUERY, MatomoDataSourceOptions, MatomoQuery } from './types';

export class DataSource extends DataSourceWithBackend<MatomoQuery, MatomoDataSourceOptions> {
  private readonly defaultSiteId?: number;

  constructor(instanceSettings: DataSourceInstanceSettings<MatomoDataSourceOptions>) {
    super(instanceSettings);
    this.defaultSiteId = instanceSettings.jsonData.defaultSiteId;
  }

  getDefaultQuery(_: CoreApp): Partial<MatomoQuery> {
    return {
      ...DEFAULT_QUERY,
      ...(this.defaultSiteId ? { siteId: String(this.defaultSiteId) } : {}),
    };
  }

  applyTemplateVariables(query: MatomoQuery, scopedVars: ScopedVars): MatomoQuery {
    return {
      ...query,
      siteId: query.siteId ? getTemplateSrv().replace(query.siteId, scopedVars) : query.siteId,
    };
  }

  filterQuery(query: MatomoQuery): boolean {
    return !query.hide && !!query.queryType;
  }
}
