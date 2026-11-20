import React, { ChangeEvent } from 'react';
import { css } from '@emotion/css';
import { DataSourcePluginOptionsEditorProps, GrafanaTheme2 } from '@grafana/data';
import { config } from '@grafana/runtime';
import { ConfigSection, ConfigSubSection, DataSourceDescription } from '@grafana/plugin-ui';
import {
  Box,
  Divider,
  Field,
  Input,
  SecretInput,
  SecretTextArea,
  Stack,
  Switch,
  Text,
  TextLink,
  useStyles2,
} from '@grafana/ui';

import {
  DEFAULT_CACHE_TTL_SECONDS,
  DEFAULT_TIMEOUT_SECONDS,
  MAX_CACHE_TTL_SECONDS,
  MAX_TIMEOUT_SECONDS,
  MatomoDataSourceOptions,
  MatomoSecureJsonData,
} from '../types';

interface Props extends DataSourcePluginOptionsEditorProps<MatomoDataSourceOptions, MatomoSecureJsonData> {}

const DOCS_URL = 'https://github.com/nluecke/grafana-matomo-datasource/blob/main/src/README.md';

type UrlProblem = 'scheme' | 'credentials' | 'query' | undefined;

/** Mirrors NormalizeURL in pkg/models/settings.go. */
export function checkUrl(raw: string): UrlProblem {
  if (!raw) {
    return undefined;
  }
  let u: URL;
  try {
    u = new URL(raw.trim());
  } catch {
    return 'scheme';
  }
  if ((u.protocol !== 'http:' && u.protocol !== 'https:') || !u.host) {
    return 'scheme';
  }
  if (u.username !== '' || u.password !== '') {
    return 'credentials';
  }
  if (u.search !== '' || u.hash !== '' || raw.includes('?')) {
    return 'query';
  }
  return undefined;
}

const URL_ERRORS: Record<NonNullable<UrlProblem>, string> = {
  scheme: 'Must start with http:// or https://',
  credentials: 'Must not contain a user name or password. Use the token field below.',
  query: 'Enter the Matomo root URL without query string or fragment.',
};

const getStyles = (theme: GrafanaTheme2) => ({
  code: css({
    fontFamily: theme.typography.fontFamilyMonospace,
    // 12px like the small body text; `typography.sm` only exists from Grafana 13.3.
    fontSize: theme.typography.pxToRem(12),
  }),
});

export function ConfigEditor(props: Props) {
  const { onOptionsChange, options } = props;
  const { jsonData, secureJsonFields, secureJsonData } = options;
  const styles = useStyles2(getStyles);

  const urlProblem = checkUrl(options.url);
  const cacheTtl = jsonData.cacheTtlSeconds ?? DEFAULT_CACHE_TTL_SECONDS;
  const cacheTtlInvalid = cacheTtl < 0 || cacheTtl > MAX_CACHE_TTL_SECONDS;
  const timeout = jsonData.timeoutSeconds ?? DEFAULT_TIMEOUT_SECONDS;
  const timeoutInvalid = timeout < 1 || timeout > MAX_TIMEOUT_SECONDS;
  const siteIdInvalid = jsonData.defaultSiteId !== undefined && !(jsonData.defaultSiteId > 0);
  const tlsConfigured = !!jsonData.tlsSkipVerify || !!jsonData.tlsAuthWithCACert;
  const additionalConfigured =
    jsonData.cacheTtlSeconds !== undefined ||
    jsonData.timeoutSeconds !== undefined ||
    !!jsonData.enableSecureSocksProxy;

  const updateJsonData = <K extends keyof MatomoDataSourceOptions>(key: K, value: MatomoDataSourceOptions[K]) => {
    onOptionsChange({ ...options, jsonData: { ...jsonData, [key]: value } });
  };

  const updateSecret = (key: keyof MatomoSecureJsonData, value: string) => {
    onOptionsChange({ ...options, secureJsonData: { ...secureJsonData, [key]: value } });
  };

  const resetSecret = (key: keyof MatomoSecureJsonData) => {
    onOptionsChange({
      ...options,
      secureJsonFields: { ...secureJsonFields, [key]: false },
      secureJsonData: { ...secureJsonData, [key]: '' },
    });
  };

  const onNumberChange =
    (key: 'cacheTtlSeconds' | 'timeoutSeconds' | 'defaultSiteId') => (event: ChangeEvent<HTMLInputElement>) => {
      const raw = event.target.value;
      updateJsonData(key, raw === '' ? undefined : Number(raw));
    };

  return (
    <>
      <DataSourceDescription dataSourceName="Matomo" docsLink={DOCS_URL} hasRequiredFields />

      <Divider spacing={4} />

      <ConfigSection
        title="Connection"
        description="The Matomo Reporting API. Grafana's backend calls it; the browser never talks to Matomo directly."
      >
        <Field
          label="URL"
          required
          description="Root URL of Matomo (the address you open Matomo with)."
          invalid={!!urlProblem}
          error={urlProblem ? URL_ERRORS[urlProblem] : undefined}
        >
          <Input
            id="config-editor-url"
            aria-label="URL"
            value={options.url}
            placeholder="https://<name>.matomo.cloud/"
            width={60}
            onChange={(e: ChangeEvent<HTMLInputElement>) => onOptionsChange({ ...options, url: e.target.value })}
          />
        </Field>
        <Stack direction="column" gap={0.5}>
          <Text variant="bodySmall" color="secondary">
            Matomo Cloud: <span className={styles.code}>{'https://<name>.matomo.cloud/'}</span>
          </Text>
          <Text variant="bodySmall" color="secondary">
            On-Premise: <span className={styles.code}>{'https://<host>/'}</span> or{' '}
            <span className={styles.code}>{'https://<host>/<path-to-matomo>/'}</span>. A trailing{' '}
            <span className={styles.code}>index.php</span> is removed.
          </Text>
        </Stack>
      </ConfigSection>

      <Divider spacing={4} />

      <ConfigSection title="Authentication">
        <Field
          label="Token"
          required
          description="A Matomo auth token (token_auth), created under Administration > Personal > Security. Sent only in the request body."
        >
          <SecretInput
            id="config-editor-token"
            aria-label="Token"
            isConfigured={!!secureJsonFields.tokenAuth}
            value={secureJsonData?.tokenAuth ?? ''}
            placeholder="Matomo token_auth"
            width={60}
            onReset={() => resetSecret('tokenAuth')}
            onChange={(e: ChangeEvent<HTMLInputElement>) => updateSecret('tokenAuth', e.target.value)}
          />
        </Field>
        <Box marginBottom={3}>
          <Stack direction="column" gap={0.5}>
            <Text variant="bodySmall" color="secondary">
              The plugin only reads. A token has the rights of its user, so use a dedicated user with view access to the
              sites you need. Matomo 6 and Matomo Cloud: set the token&apos;s access level to <em>view</em>.
            </Text>
            <Text variant="bodySmall" color="secondary">
              Enabling &quot;Only allow secure requests&quot; for the token is supported and recommended.
            </Text>
          </Stack>
        </Box>
        <Field
          label="Default site ID"
          description="Preselected site for new queries (the idSite shown in Matomo under Websites > Manage). Optional."
          invalid={siteIdInvalid}
          error={siteIdInvalid ? 'Must be a positive number' : undefined}
        >
          <Input
            id="config-editor-default-site"
            aria-label="Default site ID"
            type="number"
            min={1}
            width={20}
            value={jsonData.defaultSiteId ?? ''}
            onChange={onNumberChange('defaultSiteId')}
          />
        </Field>
      </ConfigSection>

      <Divider spacing={4} />

      <ConfigSection
        title="TLS"
        description="Only needed for an On-Premise Matomo with a certificate from a private CA."
        isCollapsible
        isInitiallyOpen={tlsConfigured}
      >
        <Field label="Skip TLS verify" description="Do not verify the server certificate. Use only for testing.">
          <Switch
            id="config-editor-tls-skip-verify"
            value={!!jsonData.tlsSkipVerify}
            onChange={(e) => updateJsonData('tlsSkipVerify', e.currentTarget.checked)}
          />
        </Field>
        <Field label="With CA cert" description="Verify the server certificate against a custom CA certificate.">
          <Switch
            id="config-editor-tls-with-ca"
            value={!!jsonData.tlsAuthWithCACert}
            onChange={(e) => updateJsonData('tlsAuthWithCACert', e.currentTarget.checked)}
          />
        </Field>
        {jsonData.tlsAuthWithCACert && (
          <Field label="CA cert" required description="PEM encoded CA certificate.">
            <SecretTextArea
              id="config-editor-tls-ca-cert"
              isConfigured={!!secureJsonFields.tlsCACert}
              placeholder="-----BEGIN CERTIFICATE-----"
              rows={6}
              cols={60}
              onReset={() => resetSecret('tlsCACert')}
              onChange={(e: ChangeEvent<HTMLTextAreaElement>) => updateSecret('tlsCACert', e.target.value)}
            />
          </Field>
        )}
      </ConfigSection>

      <Divider spacing={4} />

      <ConfigSection
        title="Additional settings"
        description="Caching, timeouts and network options."
        isCollapsible
        isInitiallyOpen={additionalConfigured}
      >
        <ConfigSubSection
          title="Caching and timeouts"
          description={
            <>
              Matomo serves pre-processed reports. Reports that are not archived yet are computed on request, which can
              take seconds for large sites. See{' '}
              <TextLink href={`${DOCS_URL}#archiving-and-data-freshness`} external>
                archiving and data freshness
              </TextLink>
              .
            </>
          }
        >
          <Field
            label="Cache TTL (seconds)"
            description={`How long responses for periods that include today are cached in the Grafana backend (0-${MAX_CACHE_TTL_SECONDS}, 0 disables the cache). Matomo itself re-processes today's reports at most every 900 seconds by default.`}
            invalid={cacheTtlInvalid}
            error={cacheTtlInvalid ? `Must be between 0 and ${MAX_CACHE_TTL_SECONDS}` : undefined}
          >
            <Input
              id="config-editor-cache-ttl"
              aria-label="Cache TTL"
              type="number"
              min={0}
              max={MAX_CACHE_TTL_SECONDS}
              width={20}
              placeholder={String(DEFAULT_CACHE_TTL_SECONDS)}
              value={jsonData.cacheTtlSeconds ?? ''}
              onChange={onNumberChange('cacheTtlSeconds')}
            />
          </Field>
          <Field
            label="Timeout (seconds)"
            description={`Maximum time for one request to Matomo (1-${MAX_TIMEOUT_SECONDS}).`}
            invalid={timeoutInvalid}
            error={timeoutInvalid ? `Must be between 1 and ${MAX_TIMEOUT_SECONDS}` : undefined}
          >
            <Input
              id="config-editor-timeout"
              aria-label="Timeout"
              type="number"
              min={1}
              max={MAX_TIMEOUT_SECONDS}
              width={20}
              placeholder={String(DEFAULT_TIMEOUT_SECONDS)}
              value={jsonData.timeoutSeconds ?? ''}
              onChange={onNumberChange('timeoutSeconds')}
            />
          </Field>
        </ConfigSubSection>

        {config.secureSocksDSProxyEnabled && (
          <ConfigSubSection
            title="Private data source connect"
            description="Reach an On-Premise Matomo in a private network through a PDC agent (Grafana Cloud)."
          >
            <Field
              label="Enabled"
              description="Route requests to Matomo through the PDC agent of this Grafana stack. The agent must reach the URL above."
            >
              <Switch
                id="config-editor-pdc"
                value={!!jsonData.enableSecureSocksProxy}
                onChange={(e) => updateJsonData('enableSecureSocksProxy', e.currentTarget.checked)}
              />
            </Field>
          </ConfigSubSection>
        )}
      </ConfigSection>
    </>
  );
}
