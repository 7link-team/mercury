# GeoIP from several databases

[简体中文](geoip.zh-CN.md)

Mercury locates the client IP of a new chat conversation with every configured GeoIP database. It keeps the answer the databases support best, and refreshes the databases on a schedule without a release.

## Scope

- Database families: MaxMind GeoLite2 City (`.mmdb`), IP2Location LITE DB11 (`.bin`), DB-IP City Lite (`.mmdb`), and ip2region (`.xdb`, IPv4 and IPv6 files).
- Static files from `IM_GEOIP_DB` (comma-separated). The family is read from the extension and, for `.mmdb`, the file metadata. Static files are never replaced.
- Downloads to `IM_GEOIP_DIR` for the families in `IM_GEOIP_SOURCES`. Each replica checks once per `IM_GEOIP_UPDATE_INTERVAL` (default `24h`, 1h to 744h) and swaps databases in place.
- The visitor panel shows the chosen place, how many databases agree on the country, and the license attributions.
- Excluded: paid editions, ISP and ASN data, coordinates, and a shared download cache between replicas.

## Selection

1. Each database that knows the address votes for its country with a weight. Mainland China (CN): ip2region 6, IP2Location 4, DB-IP 3, GeoLite2 2. Elsewhere: GeoLite2 5, DB-IP 4, IP2Location 3, ip2region 1. A file of unknown family weighs 2. The country with the highest total wins. On a tie, the database configured first wins. These weights follow the 2026 BigDataCloud accuracy reports for China and Malaysia and published city-coverage comparisons.
2. Among the databases that agree on the country, the region with the highest score wins. A region scores 10 × weight, plus 20 for each other database that names the same region.
3. The city scores 10 × weight, plus 30 for each other database that names it, plus 10 if it comes with a region. Only cities consistent with the chosen region count. A GeoLite2 city whose `accuracy_radius` exceeds 100 km counts only when another database names it.
4. Names are compared without case, spaces, punctuation, parenthesized details, or suffixes such as "City", "省", and "市".
5. ip2region marks Hong Kong, Macau and Taiwan as `CN`, so its answers for those places are mapped to HK, MO and TW. Values `0`, `-`, `unknown`, and IP2Location library messages count as empty. Private, loopback, and link-local addresses are never located.

The stored location records `geo_sources` (the families that agree on the country, most trusted first) and `geo_checked` (how many databases answered).

## Downloads

| Family | Source | Credentials | Archive | Check |
|---|---|---|---|---|
| `geolite2` | `download.maxmind.com` GeoLite2-City permalink | `IM_GEOIP_MAXMIND_ACCOUNT_ID`, `IM_GEOIP_MAXMIND_LICENSE_KEY` | tar.gz | HEAD first. MaxMind does not count HEAD against the limit of 30 downloads a day. |
| `ip2location` | `www.ip2location.com/download`, `DB11LITEBINIPV6` (also answers IPv4) | `IM_GEOIP_IP2LOCATION_TOKEN` | zip | Only after a release on the 1st or 15th (01:15 UTC). The quota is small. |
| `dbip` | `download.db-ip.com/free/dbip-city-lite-YYYY-MM.mmdb.gz` for this month, then last month, then the jsDelivr `dbip-city-lite` mirror | none | gzip | Conditional GET (ETag, Last-Modified). |
| `ip2region` | GitHub raw `data/ip2region_v4.xdb` and `data/ip2region_v6.xdb` | none | none | Conditional GET. |

`IM_GEOIP_URL_<NAME>` replaces a default URL, for example an internal mirror where GitHub or db-ip.com is blocked. The names are `GEOLITE2`, `IP2LOCATION`, `DBIP`, `IP2REGION_V4`, and `IP2REGION_V6`. A mirror must serve the same archive type.

Each download is written to a new file `<feed>-<time><ext>`, opened, and probed with 8.8.8.8 (or `2001:4860:4860::8888` for IPv6 files). The probe must return a valid country code. Only then does the database replace the old one, and the old file is deleted. `<feed>.json` holds the file name, ETag, Last-Modified, and the check and update times. On start, stored copies load before any network request, so lookups work offline. A failed check keeps the installed copy and retries within an hour. Credentials and query strings are removed from logs.

## Review dimensions

| Dimension | Decision |
|---|---|
| Evidence | Provider documentation and responses checked on 2026-12-09: the MaxMind updating guide and GeoLite EULA, IP2Location LITE terms and FAQ, the ip2region repository, the DB-IP Lite license, and jsDelivr headers. Real downloads of ip2region v4 and v6 and DB-IP passed `TestDownloadPublicFeeds`. GeoLite2 and IP2Location downloads need user accounts and are untested against the live services. |
| Scope | See Scope. |
| Rollout | Off by default. Static files keep working. Downloads start when `IM_GEOIP_DIR` and `IM_GEOIP_SOURCES` are set. Without `IM_GEOIP_SOURCES`, copies already stored in the directory still load. |
| Workflow | Per feed: missing → downloading → installed. Installed → checking → unchanged or replaced. A failed download or probe leaves the installed copy. |
| Exceptions | Unreachable provider, HTTP errors, a body over 1 GiB, a corrupt archive, `NO PERMISSION` text in place of a zip, a failed probe, or disk errors are logged and retried. No database: no location. Locations recorded before migration 42 have no sources. |
| Audit | Info log per update (feed, URL without query). Warning per failure. `<feed>.json` records the times. |
| Deletion and retention | Old downloads are deleted after a successful swap. This meets the GeoLite EULA requirement to stop using old data within 30 days only while updates keep succeeding, so watch the warnings. Stored locations follow the conversation context retention. |
| Access control | Only the server process reads the files. Agents see locations as described in [visitor context](visitor-context.md). |
| Calculations | Scores as in Selection. Integer arithmetic. |
| Modes | No UI editing. Operators configure environment variables. |
| Field dependencies | Downloads need `IM_GEOIP_DIR` and `IM_GEOIP_SOURCES`. `geolite2` without both MaxMind values, or `ip2location` without a token, is skipped with a warning. `IM_VISITOR_IP=off` disables all lookups. |
| State actions | Replacing a database waits for in-flight lookups, then closes the old reader. |
| Validation | Sources: `geolite2`, `ip2location`, `dbip`, `ip2region`, with duplicates ignored. URLs must be http or https. Interval from 1h to 744h. Country codes: two ASCII letters. Region and city: at most 128 bytes, cut on a character boundary. `geo_sources`: at most 64 bytes. |
| Data model | `conversation_contexts.geo_sources VARCHAR(64) ascii NULL` and `geo_checked TINYINT UNSIGNED NOT NULL DEFAULT 0`. No new time columns. |
| Time audit | No new `xx_at` columns. |
| Indexes | None. |
| DDL | Migration 42 (`00042_geoip_sources.sql`) adds the two columns. The down migration drops them. |
| Localization | Agreement text: zh-CN "{agree}/{checked} 个定位库一致", en-US "{agree} of {checked} databases agree", ms-MY "{agree} daripada {checked} pangkalan data sepadan". Attributions keep the providers' English wording. ip2region returns Chinese names for China, and the other databases return English names. |
| Configuration | Environment, managed by operators, changed rarely. Enum values as in Validation. |
| States | Unknown family: weight 2. No answer: no location row. Disagreement: the weighted winner, with the agreement count showing the uncertainty. |
| Core workflow impact | Conversation creation performs the in-memory lookups it already did. |
| Existing data impact | Migration 42 adds nullable columns, and existing rows show no agreement text. |
| Provider dependencies | MaxMind (account, EULA), IP2Location (account, CC BY-SA 4.0 for DB11 LITE), DB-IP (CC BY 4.0), ip2region (Apache-2.0 code; no separate data license), GitHub, and jsDelivr. Required attributions appear wherever a location is shown. |
| Compatibility | Compatible. `IM_GEOIP_DB` keeps working and now also accepts `.bin` and `.xdb` files. |
| Conflicts | Two replicas must not share one `IM_GEOIP_DIR`. Compose gives each replica its own volume. |
| Testability | `internal/geoip`: selection, name matching, ip2region parsing, the updater (download, conditional, HEAD, release schedule, fallback, archives, bad downloads, restart), and feed configuration. `TestOpenFiles` and `TestDownloadPublicFeeds` run with real files. `cmd/7link-im` covers the configuration. The HTTP integration test checks stored sources. |
| Acceptance traceability | Agreement and attribution appear in the visitor panel. The Malaysian demo conversations show "2 databases agree" with DB-IP and ip2region. There are no Figma designs; the panel follows the existing visitor panel. |
| Responsive delivery | The attribution is a full-width row in the panel and wraps at phone width. |
| Precision | Accuracy figures are third-party reports. Mobile and Southeast Asian addresses often resolve to the capital, which is why the panel shows agreement instead of implying certainty. |
