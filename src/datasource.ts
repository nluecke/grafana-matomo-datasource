import { CoreApp, DataSourceInstanceSettings, ScopedVars } from '@grafana/data';
import { DataSourceWithBackend, getTemplateSrv } from '@grafana/runtime';

import {
  DEFAULT_QUERY,
  MatomoDataSourceOptions,
  MatomoQuery,
  ReportOption,
  SegmentsResponse,
  SiteOption,
} from './types';

/**
 * Formats a variable value for a Matomo segment definition. Values are URL-encoded as
 * Matomo requires (e.g. pageUrl=@%2Fproducts), so a value cannot break out of its
 * condition. Several values are joined with ","; Matomo reads "," as OR between whole
 * conditions, so multi-value variables only make sense as a complete condition list.
 */
export function formatSegmentValue(value: string | string[]): string {
  const values = Array.isArray(value) ? value : [value];
  return values.map((v) => encodeURIComponent(v)).join(',');
}

export class DataSource extends DataSourceWithBackend<MatomoQuery, MatomoDataSourceOptions> {
  readonly defaultSiteId?: number;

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
    const srv = getTemplateSrv();
    return {
      ...query,
      siteId: query.siteId ? srv.replace(query.siteId, scopedVars) : query.siteId,
      segment: query.segment ? srv.replace(query.segment, scopedVars, formatSegmentValue) : query.segment,
    };
  }

  filterQuery(query: MatomoQuery): boolean {
    // Empty fields fall back to the defaults in the backend (summary of VisitsSummary.get).
    return !query.hide;
  }

  /** Resolves a site id that may be a template variable; '' when unresolved. */
  resolveSiteId(siteId?: string): string {
    const id = getTemplateSrv().replace(siteId ?? '');
    if (id) {
      return /^\d+$/.test(id) ? id : '';
    }
    return this.defaultSiteId ? String(this.defaultSiteId) : '';
  }

  getSites(): Promise<SiteOption[]> {
    return this.getResource<SiteOption[]>('sites');
  }

  getReports(siteId: string): Promise<ReportOption[]> {
    return this.getResource<ReportOption[]>('reports', { siteId });
  }

  getSegments(siteId: string): Promise<SegmentsResponse> {
    return this.getResource<SegmentsResponse>('segments', { siteId });
  }

  getSegmentValues(siteId: string, segment: string): Promise<string[]> {
    return this.getResource<string[]>('segment-values', { siteId, segment });
  }
}
