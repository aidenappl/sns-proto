# sns-proto

The protobuf wire contract for SNS, appleby.cloud's push notification service.
**Not AWS SNS.**

Package `sns.v1`, shared by [sns-api](https://sns-api.appleby.cloud), go-sns
and the SNS device SDKs. Served by sns-api over Connect, so the same services
speak gRPC, gRPC-Web and Connect JSON.

| Service | For | What |
|---|---|---|
| `MessagesService` | backends (`sns_` key) | Send messages; read them with delivery counts and deliveries |
| `SubscriptionsService` | backends (`SetSubscriptionTest`: admins) | Register, batch-register, look up, list (filter by `is_test`) and delete push subscriptions; mark one as a labelled test device |
| `UsersService` | backends | User profiles (searchable by external id), reachability, engagement, tags, devices and device detail; delete a user |
| `OutcomesService` | backends | Record and list outcomes (conversions), with attribution |
| `AnalyticsService` | backends, dashboard | Message funnels, app trends, event timelines |
| `EventsService` | backends, dashboard | `WatchEvents`: a live stream of delivery, interaction, outcome, subscription and device events |
| `WebhooksService` | backends, dashboard | Signed per-app webhooks |
| `SdkService` | devices (SNS SDKs) | Report device state, upsert the push subscription, identify/logout, batched interaction events and outcomes, reset the badge. Authenticated by the app's public id (`X-SNS-App`) to create an install, then by that install's own token. Refusals carry a stable `SdkErrorReason` code (AGENTS.md) |
| `OrgsService`, `AppsService` | admins | Orgs, their members, invites and audit log; apps (including their SDK browser origins), platforms, provider credentials, server keys, identity keys |
| `AccountsService` | admins | Who am I; SNS's own accounts and their `snp_` personal tokens |

The message contract (`content.proto`) is platform-neutral: title, subtitle,
body, url, media, up to 3 actions, sender, thread and collapse keys, data, TTL,
priority, kind and badge, plus per-platform override blocks (`ios` now;
`android` and `web` are claimed but not supported yet). It accepts everything
sns-api v0's REST API accepts.

## Use it

**Go:**

```sh
go get github.com/aidenappl/sns-proto@latest
```

```go
import (
	snsv1 "github.com/aidenappl/sns-proto/gen/go/sns/v1"
	"github.com/aidenappl/sns-proto/gen/go/sns/v1/snsv1connect"
)

client := snsv1connect.NewMessagesServiceClient(http.DefaultClient, "https://sns-api.appleby.cloud")
```

Most Go backends should use go-sns instead.

**TypeScript, Swift, Kotlin:** generate from a pinned tag in your repo with
`buf generate` (see AGENTS.md, "How consumers pin").

## Develop

```sh
buf lint && buf format -w
buf generate                     # commit gen/go with the proto change
go build ./... && go test ./...
buf breaking --against '.git#branch=main'
```

Changes are additive only. CI fails any wire- or source-breaking change. The
rules are in [AGENTS.md](AGENTS.md).
