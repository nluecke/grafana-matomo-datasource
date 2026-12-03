import { CoreApp, DataSourceInstanceSettings, MetricFindValue, ScopedVars } from '@grafana/data';
import { DataSourceWithBackend, getTemplateSrv } from '@grafana/runtime';

import {
  DEFAULT_QUERY,
  MatomoDataSourceOptions,
  MatomoQuery,
  MatomoVariableQuery,
  ReportOption,
  SegmentsResponse,
  SiteOption,
} from './types';
import { MatomoVariableSupport } from './variables';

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

/** A segment that is only a variable (`$segment`, `${segment}`), e.g. of saved segments. */
const WHOLE_VARIABLE = /^\$(\w+|\{\w+(:\w+)?\})$/;

/**
 * Replaces variables in a segment. A segment consisting of a single variable takes its
 * value as a complete definition (saved segments are already encoded); variables inside
 * a definition are values of a condition and get URL-encoded.
 */
export function interpolateSegment(
  segment: string,
  replace: (target: string, format: (value: string | string[]) => string) => string
): string {
  const trimmed = segment.trim();
  if (WHOLE_VARIABLE.test(trimmed)) {
    return replace(trimmed, (v) => (Array.isArray(v) ? v.join(',') : v));
  }
  return replace(segment, formatSegmentValue);
}

export class DataSource extends DataSourceWithBackend<MatomoQuery, MatomoDataSourceOptions> {
  readonly defaultSiteId?: number;

  constructor(instanceSettings: DataSourceInstanceSettings<MatomoDataSourceOptions>) {
    super(instanceSettings);
    this.defaultSiteId = instanceSettings.jsonData.defaultSiteId;
    this.variables = new MatomoVariableSupport(this);
    // Matomo annotations as Grafana annotations; the query editor shows site and
    // "starred only" for this query type.
    this.annotations = {
      getDefaultQuery: () => ({ queryType: 'annotations' }),
      prepareQuery: (anno) => ({ ...anno.target, refId: anno.target?.refId ?? 'Anno', queryType: 'annotations' }),
    };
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
      segment: query.segment
        ? interpolateSegment(query.segment, (target, format) => srv.replace(target, scopedVars, format))
        : query.segment,
    };
  }

  filterQuery(query: MatomoQuery): boolean {
    // Empty fields fall back to the defaults in the backend (summary of VisitsSummary.get).
    return !query.hide;
  }

  /** Resolves a site id that may be a template variable; '' when unresolved. */
  resolveSiteId(siteId?: string, scopedVars?: ScopedVars): string {
    const id = getTemplateSrv().replace(siteId ?? '', scopedVars);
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

  /** Matomo root URL configured for this data source, ending with "/". */
  async getMatomoUrl(): Promise<string> {
    const { url } = await this.getResource<{ url: string }>('matomo-url');
    return url;
  }

  /** Values of a query variable. */
  async findVariableValues(query: MatomoVariableQuery, scopedVars?: ScopedVars): Promise<MetricFindValue[]> {
    if ((query.type ?? 'sites') === 'sites') {
      const sites = await this.getSites();
      return sites.map((s) => ({ text: s.name, value: String(s.id) }));
    }
    if (query.type === 'matomoUrl') {
      const url = await this.getMatomoUrl();
      return url ? [{ text: url, value: url }] : [];
    }
    const siteId = this.resolveSiteId(query.siteId, scopedVars);
    if (!siteId) {
      return [];
    }
    if (query.type === 'segments') {
      const { saved } = await this.getSegments(siteId);
      return saved.map((s) => ({ text: s.name, value: s.segment }));
    }
    const segment = getTemplateSrv().replace(query.segment ?? '', scopedVars);
    if (!segment) {
      return [];
    }
    const values = await this.getSegmentValues(siteId, segment);
    return values.map((v) => ({ text: String(v), value: String(v) }));
  }
}
