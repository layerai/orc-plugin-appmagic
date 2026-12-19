# ORC plugin for AppMagic

The [AppMagic](https://appmagic.rocks) feed plugin for [ORC](https://github.com/layerai/orc), the
Open Runtime for Creatives. It feeds a project with market data from your AppMagic account, such
as an app's top ad creatives, store top charts, trending apps, soft launches and live ops
updates. orc pins each feed's snapshot in `orc.lock`, so every build reads the same data until you
take a new one.

> Status: early. The plugin reads AppMagic's API and never writes to it. It follows AppMagic's
> published API description at `https://api.appmagic.rocks/v1/docs`; report a response it gets
> wrong.

## Use it

Requires orc 0.7.0 or later.

```yaml
# project.yaml
plugins:
  appmagic:
    source: layerai/orc-plugin-appmagic
    version: "~> 0.1"
routes:
  feeds:
    "appmagic://": appmagic
```

```yaml
# feeds.yaml
version: orc/v1
kind: Feed
name: rival_creatives
source: appmagic://adint/application-ads?appIds=1482155847&country=US&dateFrom=4w&dateTo=yesterday&sort=score&aggregation=week&count=20
use: inspiration
on_change: propose
```

AppMagic's API takes your account's login and password as HTTP Basic authentication. Give orc
both, encoded the way Basic authentication sends them:

```sh
export ORC_CREDENTIAL_APPMAGIC=$(printf '%s' 'you@example.com:password' | base64)
orc init          # installs the plugin and shows what it asks for
orc feed update   # pins each feed's first snapshot in orc.lock
```

`orc init` asks you to approve what the plugin may do:
- **Hosts:** `api.appmagic.rocks`.
- **Credential:** `appmagic`, your encoded login, sent by orc as `Authorization: Basic ...`.

The plugin never sees the login, and it is never written to `orc.lock`. A source that holds a
login (`appmagic://you:password@...`) is refused, so a password pasted into a project does not get
committed.

## Sources

A source names an AppMagic API endpoint and its parameters, as AppMagic documents them:

```text
appmagic://<endpoint>?<parameters>
GET https://api.appmagic.rocks/v1/<endpoint>?<parameters>
```

Any `GET` endpoint your plan includes works. Repeat a parameter that takes several values
(`tag_ids=1&tag_ids=2`). These are the ones made for feeds:

| Feed | Source |
| --- | --- |
| An app's top ad creatives | `appmagic://adint/application-ads?appIds=1482155847&country=US&dateFrom=4w&dateTo=yesterday&sort=score&aggregation=week` |
| Top grossing chart | `appmagic://tops/applications?store=2&country=US&sort=top_grossing&date=yesterday&limit=25` |
| Top chart across stores | `appmagic://tops/united-applications?store=5&country=WW&sort=top_free&date=yesterday&aggregation=weekly` |
| Trending apps | `appmagic://tops/trending?store=4&type=top_free&country=US&date_from=4w&date_to=yesterday&kind=games` |
| Soft launches | `appmagic://tops/soft-launches?store=5&include_countries=PH&date_from=8w&date_to=yesterday&sort=current_app_downloads` |
| Live ops updates | `appmagic://live-ops/updates?game_name=Royal+Match` |
| Store featuring | `appmagic://featuring?store=2&store_application_id=1482155847&country=US&date=yesterday` |

`store` is 1 for Google Play, 2 for the iPhone App Store, 3 for the iPad App Store, and, where an
endpoint takes them, 4 for iPhone and iPad and 5 for every store.

`date`, `date_from`, `date_to`, `dateFrom`, `dateTo`, `createdDateFrom` and `createdDateTo` take a
date (`2026-12-01`), or a date relative to the day the feed is fetched, in UTC: `today`,
`yesterday`, `7d` (7 days ago) or `4w` (4 weeks ago). With a relative date, a feed follows the
market: each fetch asks for the latest period, and `on_change` decides when a new snapshot
replaces the pinned one. `appmagic://last-date` is the latest date AppMagic has all its metrics
for.

The plugin reads one page: set `limit`, or `count` for creatives, for the number of items.

## Snapshots

A list response whose items each have their own ID becomes a list of items: each keeps AppMagic's
fields, and gains a string `id` and its `rank` (1 for the first) in the response, so a reference
can select one. The `id` is the first of these the item has:

| Field | Items |
| --- | --- |
| `id` | Ad creatives, live ops updates, united apps and publishers |
| `united_application_id` | United top charts, trending apps |
| `united_publisher_id` | Top publishers |
| `store_application_id`, `storeApplicationId` | Store top charts, soft launches, featuring |
| `application.id` | Advanced search results and similar apps |

```yaml
# An asset inspired by the rival's best creative this month
version: orc/v1
kind: Asset
name: hook_test
recipe: video.ad
from: feed.rival_creatives#c80cd228-d2ce-44f7-a764-84411d935283
```

Any other response, such as a history with a row per date, is the snapshot as it is, and
`feed.<name>.<field>` reads a value from it.

## Errors

A feed that cannot be fetched keeps its pinned snapshot, and orc says why. A rejected login
(401), an endpoint outside your plan (403) and refused parameters (400 or 422, with AppMagic's
message) are reported; rate limits (429) and server errors are retried.

## Develop

```sh
mise install
go test ./...          # unit tests, and the plugin inside orc against a fake of AppMagic
GOOS=wasip1 GOARCH=wasm go build -buildmode=c-shared -o plugin.wasm .
```

Tests never call AppMagic. To try a source against your account, point a project's
`plugins.appmagic` at `path: plugin.wasm`.

## License

[Apache License 2.0](LICENSE).
