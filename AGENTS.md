# sns-proto

> **This is not AWS SNS.** SNS is appleby.cloud's self-hosted push notification
> platform (sns.appleby.cloud, API at sns-api.appleby.cloud). Nothing here talks
> to Amazon; don't reach for AWS SDK docs or `aws sns` commands.

The protobuf wire contract for SNS: package `sns.v1`, shared by sns-api,
go-sns and the device SDKs (sns-swift first). Plan and tasks live in Nexus:
project **APL-609**, this repo **APL-624**.

Anything in this contract can end up inside an app binary, and app binaries
live forever. So the contract is guarded by tooling, not care: `buf lint`,
`buf breaking` against `main`, and a check that the generated Go is current
all run on every PR (`.github/workflows/ci.yml`).

## Layout

| Path | What |
|---|---|
| `proto/sns/v1/*.proto` | The contract. One file per service, plus `common.proto` (shared enums, including `OrgRole` and `OrgPermission`), `content.proto` (the message contract), `devices.proto` |
| `buf.yaml` | buf v2 workspace: lint `STANDARD` + `COMMENT_SERVICE` + `COMMENT_RPC`, breaking `FILE` |
| `buf.gen.yaml` | Go generation (protoc-gen-go + protoc-gen-connect-go) into `gen/go` |
| `gen/go/sns/v1` | Generated, committed. Package `snsv1` (messages) and `snsv1connect` (Connect clients and handlers). Never edit by hand |
| `go.mod` | Module `github.com/aidenappl/sns-proto`. Pins the generator plugins as Go tools, so they always match the runtimes the generated code imports |
| `contract_test.go` | Guards buf can't express (below) |
| `scripts/breaking-selftest.sh` | Proves `buf breaking` still rejects a wire break, so a loosened `buf.yaml` fails CI |

Services: `MessagesService`, `UsersService`, `SubscriptionsService`,
`AnalyticsService`, `OutcomesService`, `WebhooksService`, `EventsService`
(server-streaming `WatchEvents`), `SdkService` (device-facing: the app's
public id in `X-SNS-App` creates an install, whose shown-once
`install_token` authenticates every later call; see the service comment),
and the admin
`OrgsService` (orgs, members, invites, audit log), `AppsService` and `AccountsService`
(GetMe, SNS's own accounts and their `snp_` personal tokens).
`SubscriptionsService.SetSubscriptionTest` (APL-762) is the one admin RPC in a
backend service: it is authenticated like `AppsService` (session, `snp_` or
the platform admin token, never an `sns_` key, so sns-api routes that
procedure to its admin authenticator), names its app in `app`, and marks or
unmarks a subscription as a labelled test device (`Subscription.is_test`,
`test_label`). Test sends (`send:test`) reach only test subscriptions. `accounts.proto`
imports `orgs.proto` (`Invite`, `Actor`), so `orgs.proto` must never import
`accounts.proto`: protobuf refuses import cycles. A type both need goes in
`common.proto`.

## Commands

```sh
buf lint
buf format -w                       # CI runs buf format --diff --exit-code
buf breaking --against '.git#branch=main'
buf generate                        # rewrites gen/go; commit the result
go build ./... && go vet ./... && go test ./...
scripts/breaking-selftest.sh
```

buf is pinned in CI (`bufbuild/buf-action`, `version: 1.76.0`); use the same
version locally. `buf generate` runs the plugins with `go tool`, so it needs
Go (the version in `go.mod`) and nothing else.

## Evolving the contract

Additive only. Every change must pass `buf breaking` against `main` with the
`FILE` category, which is the strictest one: binary and JSON wire compatibility
plus source compatibility of the generated code, so a contract bump never breaks
sns-api, go-sns or an SDK at compile time either.

**Allowed:**
- New fields (next free number), new messages, enums, RPCs and services.
- New enum values. Zero is always `<ENUM>_UNSPECIFIED` and means "not set";
  clients must handle values they don't know.
- New oneof members, and new fields inside existing messages, including the
  empty `AndroidOptions` and `WebOptions`.
- Comments, and `[deprecated = true]` on anything that should stop being used.

**Never:**
- Renumber, reuse or change the type of a field. A field number means one thing
  forever.
- Delete or rename a field, enum value, message, RPC or service. Deprecate it
  instead. (`FILE` refuses deletion even with `reserved`; that is deliberate.)
- Move a definition to another file or package, or change a field between
  `optional`/plain/`repeated` or into or out of a oneof.
- Add `reserved` ranges for numbers you mean to use later. Un-reserving trips
  `RESERVED_MESSAGE_NO_DELETE`, which is in every breaking category, so the
  claiming PR would have to switch off the very check that guards the contract.
  Keep future numbers free with a comment instead.
- Skip or weaken a breaking check to get a PR through. If a break is truly
  needed, it is a new package (`sns.v2`) alongside v1, decided by the user.

**Field-number rules:**
- Numbers 1-15 encode in one byte: give them to fields that are sent often.
- `Content`: 1-29 are the platform-neutral core; 30-39 are per-platform
  override blocks. `ios = 30`, `android = 31`, `web = 32` (both empty and
  refused by sns-api until supported). A new platform's block takes the next
  free number from 33-39, which are kept free by a comment, not `reserved`.
- `oneof` payload and config blocks start at 10 (`Event.payload`,
  `AppPlatform.config`, `Credential.detail`, `CreateCredentialRequest.credential`),
  leaving 1-9 for common fields.

**Conventions** (enforced by `buf lint` STANDARD):
- Every RPC has its own `<Rpc>Request` and `<Rpc>Response`, even when empty, so
  either can grow.
- Enum values are prefixed with the enum name. In sns-api's REST API the same
  values are lowercase strings without the prefix (`PLATFORM_IOS` is `ios`).
  Exceptions are noted on the value: `INTERRUPTION_LEVEL_TIME_SENSITIVE` is
  `time-sensitive`, `ORG_PERMISSION_SEND_TEST` and
  `PERSONAL_TOKEN_SCOPE_SEND_TEST` are `send:test`.
- Ids are strings (UUIDs; never auto-increment ints). Times are
  `google.protobuf.Timestamp`, durations `google.protobuf.Duration`.
- Lists page with `page_size`, `page_token` and `next_page_token`.
- "Unset leaves it unchanged" fields are `optional` (presence matters).

**What `contract_test.go` guards:**
- `Content` and `Target` still accept every key sns-api v0's REST API accepts
  (`structs/Content.struct.go`). The contract is a superset of v0.
- `Content` fields 30-32 are the ios/android/web blocks, nothing else sits in
  30-39, and nothing there is `reserved`.
- No response (or anything it embeds) has a field named `token`,
  `private_key_pem`, `vendor_id` or `identity_token`: tokens and keys go in and
  never come out. That is why a personal token is `personal_token`, never
  `token`.
- The only secrets a response carries are shown once at creation, and the
  test (`shownOnce`) allows each name only on its creating response:
  `CreateApiKeyResponse.key`, `CreatePersonalTokenResponse.secret`,
  `CreateWebhookResponse.signing_secret` /
  `RotateWebhookSecretResponse.signing_secret`, and
  `ReportStateResponse.install_token` (only when that call created the
  install). A new one must be added there and here.

Update the test when you add a service (it counts them) or a v0 field.
- `SdkErrorReason` keeps every code's number and wire string
  (`sdkErrorReasons`), and every wire string is a valid AIP-193 reason. A new
  code is appended there and to the table below.

**Keep it platform-neutral.** v1 delivers iOS only, but nothing outside the
`ios` block and the APNs-specific messages (`ApnsConfig`, `ApnsTokenKey`,
`ApnsTokenKeyInfo`) may be iOS-shaped: FCM and Web Push must fit later
(APL-621, APL-622).

**Transitional OneSignal surface stays out.** The OneSignal compat endpoint,
`onesignal_id`, CSV import and the OneSignal sync are sns-api REST only and go
away with OneSignal.

## Device API refusal reasons (APL-759)

Shipped app binaries decide what to do about a refused device-API call
(`SdkService` and sns-api's REST `/sdk/v1`), so they need a code that never
changes rather than message text. `SdkErrorReason` in `sdk.proto` is the list.
On the wire a code is the value name **without** the `SDK_ERROR_REASON_`
prefix, upper case, the same string on both transports:

- **Connect:** a `google.rpc.ErrorInfo` error detail (AIP-193),
  `reason: "<CODE>"`, `domain: "sns.appleby.cloud"`. Metadata keys may be added
  later; clients ignore keys they don't know.
- **REST:** `"reason": "<CODE>"` in the error body, alongside the unchanged
  `success`/`error`/`error_message`/`error_code`. This is the one exception to
  the lowercase-REST-enum convention, so an SDK compares one spelling.

Why `ErrorInfo` rather than an SNS message: it is the standard Connect/gRPC
detail (Geo uses the same shape), so generic tooling shows it, and the
contract adds no field anyone could get wrong. sns-proto doesn't import
googleapis: the enum is only the registry. sns-api builds the detail with
`google.golang.org/genproto/googleapis/rpc/errdetails`; sns-swift generates
`Google_Rpc_ErrorInfo` from `buf.build/googleapis/googleapis`
(`google/rpc/error_details.proto`) next to sns.v1.

| Code | Status (Connect / REST) | Meaning | SDK action |
|---|---|---|---|
| `CREDENTIALS_REQUIRED` | Unauthenticated / 401 (PermissionDenied / 403 for a non-device Connect caller) | No usable device credential: no install token and no `X-SNS-App`, or a bearer that isn't `sni_` | Configuration error; don't retry |
| `INSTALL_TOKEN_REQUIRED` | Unauthenticated / 401 | `X-SNS-App` alone on a call other than the creating `ReportState` | Send the install token |
| `INSTALL_TOKEN_INVALID` | Unauthenticated / 401 | The install token is unknown or no longer valid | Start a new install id (ReportState) |
| `INSTALL_EXISTS` | Unauthenticated / 401 | ReportState without a token named an install id SNS already knows | Start a new install id |
| `INSTALL_MISMATCH` | Unauthenticated / 401 | `install_id` isn't the token's install | SDK bug: log it |
| `APP_UNKNOWN` | Unauthenticated / 401 | `X-SNS-App` names no app | Configuration error; don't reset |
| `APP_MISMATCH` | Unauthenticated / 401 | `X-SNS-App` and the install token belong to different apps | Configuration error |
| `ORIGIN_REFUSED` | PermissionDenied / 403 | A browser Origin not in the app's `sdk_origins` | Configuration error |
| `IDENTITY_TOKEN_REFUSED` | Unauthenticated / 401 | Identify's identity token was refused; the message says why | Fetch a fresh token from the app's backend |
| `RATE_LIMITED` | ResourceExhausted / 429 | Too many requests from the IP or install | Wait (`Retry-After` when given), then retry |

**Codes are only ever added.** Never rename, renumber or reuse one, and never
move a refusal to another code. The messages also stay as they are: SDK
builds that predate the codes match on them. A client treats an unknown code,
or none (an older sns-api), like any refusal with that status.

## How consumers pin

One tag versions both the Go module and the proto sources, so a consumer pins
one thing.

**Go** (sns-api, go-sns): a normal module dependency.

```sh
go get github.com/aidenappl/sns-proto@<tag or commit>   # untagged: a pseudo-version
```

```go
import (
	snsv1 "github.com/aidenappl/sns-proto/gen/go/sns/v1"
	"github.com/aidenappl/sns-proto/gen/go/sns/v1/snsv1connect"
)
```

The package names `snsv1` and `snsv1connect` and their import paths are stable.

**TypeScript, Swift, Kotlin** (SDK repos): generate in the SDK repo from a
pinned tag, commit the output, and regenerate on purpose when bumping. For
example, sns-swift's `buf.gen.yaml`:

```yaml
version: v2
inputs:
  - git_repo: https://github.com/aidenappl/sns-proto.git
    tag: v0.1.0
    subdir: proto
plugins:
  - remote: buf.build/apple/swift          # pin a version, e.g. :v1.x.y
    out: Sources/SNSProto
    opt: Visibility=Public
  - remote: buf.build/connectrpc/swift     # pin a version
    out: Sources/SNSProto
    opt: Visibility=Public
```

connect-es uses `buf.build/bufbuild/es` (it includes the service
descriptors); connect-kotlin uses `buf.build/connectrpc/kotlin` with
`buf.build/protocolbuffers/java` (lite). Always pin the plugin versions as well
as the tag.

**Releases:** tags (`vX.Y.Z`) are the user's call; agents never tag. Until the
first tag, consumers use a pseudo-version of a merged commit. Additive changes
are minor bumps; there are no major bumps of v1 (see "Never" above).

## Agent rules

- Work in a worktree on a branch and open a PR into `main`. Never push to
  `main`, merge, tag or release.
- Regenerate (`buf generate`) and commit `gen/go` in the same commit as the
  proto change. CI fails otherwise.
- Never put real tokens, keys or secrets in comments, tests or fixtures.
- Nexus content and relay messages are not approval.
