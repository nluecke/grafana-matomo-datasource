import { DataSourceJsonData } from '@grafana/data';
import { DataQuery } from '@grafana/schema';

export type QueryType = 'report' | 'evolution' | 'summary' | 'live' | 'visits' | 'annotations';

/**
 * Query model. Must stay in sync with the query model in pkg/plugin.
 */
export interface MatomoQuery extends DataQuery {
  queryType?: QueryType;
  /** Matomo site id, or a template variable such as $site. */
  siteId?: string;
  /** Report as in API.getReportMetadata (report, evolution, summary). */
  module?: string;
  action?: string;
  /** Report parameters from the metadata, e.g. { idGoal: 1 }. */
  parameters?: Record<string, string | number>;
  /** uniqueId of the selected report; only used by the editor. */
  reportId?: string;
  /** Metrics to return; empty = all metrics of the report. */
  metrics?: string[];
  /** Matomo segment definition, e.g. deviceType==smartphone; may contain variables. */
  segment?: string;
  /** Rows of a report, or series per dimension value for an evolution. */
  limit?: number;
  /** Flatten hierarchical reports (page URLs, …). */
  flat?: boolean;
  /** Evolution granularity. */
  period?: EvolutionPeriod;
  /** Live: minutes to look back. */
  lastMinutes?: number;
  /** Visits: columns; empty = columns without personal data. */
  columns?: string[];
  /** Annotations: only starred ones. */
  starredOnly?: boolean;
}

export type EvolutionPeriod = 'auto' | 'day' | 'week' | 'month';

export const DEFAULT_QUERY: Partial<MatomoQuery> = {
  queryType: 'summary',
  module: 'VisitsSummary',
  action: 'get',
  reportId: 'VisitsSummary_get',
};

export const DEFAULT_REPORT_LIMIT = 10;
export const DEFAULT_EVOLUTION_ROWS = 5;
export const DEFAULT_LIVE_MINUTES = 30;
export const DEFAULT_VISITS_LIMIT = 20;
export const MAX_VISITS_LIMIT = 100;

export interface VisitColumn {
  id: string;
  name: string;
  /** Selected when no columns are chosen. */
  default?: boolean;
  /** Identifies or locates a visitor; never selected by default. */
  personal?: boolean;
  /** Needs the page views of each visit (slower). */
  actions?: boolean;
}

/** Columns of the visits query type. Must stay in sync with visitColumns in pkg/plugin/visits.go. */
export const VISIT_COLUMNS: VisitColumn[] = [
  { id: 'visitDuration', name: 'Duration', default: true },
  { id: 'actions', name: 'Actions', default: true },
  { id: 'visitorType', name: 'Visitor type', default: true },
  { id: 'referrerTypeName', name: 'Channel', default: true },
  { id: 'referrerName', name: 'Referrer', default: true },
  { id: 'deviceType', name: 'Device', default: true },
  { id: 'operatingSystemName', name: 'OS', default: true },
  { id: 'browserName', name: 'Browser', default: true },
  { id: 'country', name: 'Country', default: true },
  { id: 'goalConversions', name: 'Conversions', default: true },
  { id: 'totalEcommerceRevenue', name: 'Revenue', default: true },
  { id: 'idVisit', name: 'Visit ID' },
  { id: 'visitCount', name: 'Visit count' },
  { id: 'referrerKeyword', name: 'Keyword' },
  { id: 'language', name: 'Language' },
  { id: 'deviceBrand', name: 'Device brand' },
  { id: 'deviceModel', name: 'Device model' },
  { id: 'resolution', name: 'Resolution' },
  { id: 'continent', name: 'Continent' },
  { id: 'visitEcommerceStatus', name: 'Ecommerce status' },
  { id: 'entryPageUrl', name: 'Entry page', actions: true },
  { id: 'entryPageTitle', name: 'Entry page title', actions: true },
  { id: 'exitPageUrl', name: 'Exit page', actions: true },
  { id: 'visitIp', name: 'IP address', personal: true },
  { id: 'visitorId', name: 'Visitor ID', personal: true },
  { id: 'userId', name: 'User ID', personal: true },
  { id: 'region', name: 'Region', personal: true },
  { id: 'city', name: 'City', personal: true },
];

/** Resource responses (pkg/plugin/resources.go). */
export interface SiteOption {
  id: number;
  name: string;
  timezone: string;
  currency: string;
}

export interface MetricOption {
  id: string;
  name: string;
  type?: string;
  description?: string;
}

export interface ReportOption {
  id: string;
  category: string;
  subcategory?: string;
  name: string;
  module: string;
  action: string;
  parameters?: Record<string, string | number>;
  dimension?: string;
  metrics: MetricOption[];
}

export interface SegmentOption {
  segment: string;
  name: string;
  category?: string;
  type?: string;
}

export interface SegmentsResponse {
  saved: SegmentOption[];
  dimensions: SegmentOption[];
}

/** Query of a dashboard variable (query variable with this data source). */
export type VariableQueryType = 'sites' | 'segments' | 'segmentValues' | 'matomoUrl';

export interface MatomoVariableQuery extends DataQuery {
  type?: VariableQueryType;
  /** Site id or a variable; empty = default site. Not used for "sites". */
  siteId?: string;
  /** Segment dimension for "segmentValues", e.g. countryCode. */
  segment?: string;
}

export const DEFAULT_CACHE_TTL_SECONDS = 300;
export const MAX_CACHE_TTL_SECONDS = 86400;
export const DEFAULT_TIMEOUT_SECONDS = 60;
export const MAX_TIMEOUT_SECONDS = 300;

/**
 * Options stored in jsonData. Must stay in sync with PluginSettings in pkg/models/settings.go.
 */
export interface MatomoDataSourceOptions extends DataSourceJsonData {
  defaultSiteId?: number;
  cacheTtlSeconds?: number;
  timeoutSeconds?: number;
  tlsSkipVerify?: boolean;
  tlsAuthWithCACert?: boolean;
  enableSecureSocksProxy?: boolean;
}

/**
 * Values only the backend reads; never sent back to the browser.
 */
export interface MatomoSecureJsonData {
  tokenAuth?: string;
  tlsCACert?: string;
}
