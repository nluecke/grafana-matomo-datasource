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
}

export const DEFAULT_QUERY: Partial<MatomoQuery> = {
  queryType: 'summary',
};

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
