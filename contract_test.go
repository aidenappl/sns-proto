package snsproto_test

// Guards for promises the contract makes that buf can't check: Content stays
// a superset of sns-api v0's REST content, the platform override blocks keep
// their numbers, and no response ever carries a provider token or private key.

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"

	snsv1 "github.com/aidenappl/sns-proto/gen/go/sns/v1"
)

// v0Content lists every JSON key sns-api v0 accepts in "content"
// (structs/Content.struct.go), per message.
var v0Content = map[protoreflect.Message][]string{
	(&snsv1.Content{}).ProtoReflect(): {
		"title", "subtitle", "body", "url", "media", "actions", "thread_key",
		"collapse_key", "category", "data", "ttl_seconds", "priority", "kind",
		"content_available", "badge", "ios",
	},
	(&snsv1.Media{}).ProtoReflect():      {"type", "url"},
	(&snsv1.Action{}).ProtoReflect():     {"id", "title", "type", "url"},
	(&snsv1.Badge{}).ProtoReflect():      {"set", "increment"},
	(&snsv1.IosOptions{}).ProtoReflect(): {"interruption_level", "relevance_score", "sound", "summary_arg"},
	(&snsv1.Target{}).ProtoReflect():     {"external_ids", "subscription_ids"},
}

func TestContentIsSupersetOfV0(t *testing.T) {
	for m, keys := range v0Content {
		fields := m.Descriptor().Fields()
		for _, k := range keys {
			f := fields.ByName(protoreflect.Name(k))
			if f == nil {
				t.Errorf("%s has no field %q, which sns-api v0 accepts", m.Descriptor().FullName(), k)
				continue
			}
			if f.JSONName() != k && f.TextName() != k {
				t.Errorf("%s.%s: JSON name %q", m.Descriptor().FullName(), k, f.JSONName())
			}
		}
	}
}

func TestPlatformOverrideBlocks(t *testing.T) {
	fields := (&snsv1.Content{}).ProtoReflect().Descriptor().Fields()
	want := map[protoreflect.FieldNumber]protoreflect.Name{30: "ios", 31: "android", 32: "web"}
	for num, name := range want {
		f := fields.ByNumber(num)
		if f == nil || f.Name() != name || f.Kind() != protoreflect.MessageKind {
			t.Errorf("Content field %d must be the %s override block", num, name)
		}
	}
	for n := protoreflect.FieldNumber(1); n <= 39; n++ {
		f := fields.ByNumber(n)
		if f == nil {
			continue
		}
		if n >= 30 && want[n] == "" {
			t.Errorf("Content field %d (%s): 33-39 are kept for platform override blocks", n, f.Name())
		}
	}
	reserved := (&snsv1.Content{}).ProtoReflect().Descriptor().ReservedRanges()
	for i := 0; i < reserved.Len(); i++ {
		r := reserved.Get(i)
		if r[0] <= 39 && r[1] > 30 {
			t.Errorf("Content reserves %d-%d: don't `reserved` platform block numbers, claiming one later fails buf breaking", r[0], r[1]-1)
		}
	}
}

// secretFields may appear in requests only. The values a response may carry
// once (a new server key, personal token, webhook signing secret or install
// token) are named
// differently on purpose and listed in shownOnce and AGENTS.md.
var secretFields = map[protoreflect.Name]bool{"token": true, "private_key_pem": true, "vendor_id": true, "identity_token": true}

// shownOnce are the secrets a response may carry, each only on the response
// that creates it: nothing else may answer with a field of these names.
var shownOnce = map[protoreflect.Name][]protoreflect.FullName{
	"key":            {"sns.v1.CreateApiKeyResponse"},
	"secret":         {"sns.v1.CreatePersonalTokenResponse"},
	"signing_secret": {"sns.v1.CreateWebhookResponse", "sns.v1.RotateWebhookSecretResponse"},
	"install_token":  {"sns.v1.ReportStateResponse"},
}

func TestShownOnceSecretsExist(t *testing.T) {
	for name, msgs := range shownOnce {
		for _, m := range msgs {
			d, err := protoregistry.GlobalFiles.FindDescriptorByName(m)
			md, ok := d.(protoreflect.MessageDescriptor)
			if err != nil || !ok || md.Fields().ByName(name) == nil {
				t.Errorf("shownOnce lists %s.%s, which does not exist", m, name)
			}
		}
	}
}

func TestResponsesNeverCarryTokensOrKeys(t *testing.T) {
	var services []protoreflect.ServiceDescriptor
	protoregistry.GlobalFiles.RangeFilesByPackage("sns.v1", func(fd protoreflect.FileDescriptor) bool {
		for i := 0; i < fd.Services().Len(); i++ {
			services = append(services, fd.Services().Get(i))
		}
		return true
	})
	if len(services) != 11 {
		t.Fatalf("found %d services in sns.v1, want 11: update this test when adding one", len(services))
	}
	for _, s := range services {
		for i := 0; i < s.Methods().Len(); i++ {
			m := s.Methods().Get(i)
			walk(t, m.Output(), string(m.FullName()), map[protoreflect.FullName]bool{})
		}
	}
}

func walk(t *testing.T, md protoreflect.MessageDescriptor, path string, seen map[protoreflect.FullName]bool) {
	if seen[md.FullName()] {
		return
	}
	seen[md.FullName()] = true
	for i := 0; i < md.Fields().Len(); i++ {
		f := md.Fields().Get(i)
		p := path + "." + string(f.Name())
		if secretFields[f.Name()] {
			t.Errorf("%s: responses must never carry %q", p, f.Name())
		}
		if allowed, ok := shownOnce[f.Name()]; ok && !md.IsMapEntry() && !slices.Contains(allowed, md.FullName()) {
			t.Errorf("%s: only %v may carry %q, a secret shown once", p, allowed, f.Name())
		}
		if f.Message() != nil {
			walk(t, f.Message(), p, seen)
		}
		if f.IsMap() && f.MapValue().Message() != nil {
			walk(t, f.MapValue().Message(), p, seen)
		}
	}
}

// sdkErrorReasons are the device API's refusal codes as SDKs see them on the
// wire (ErrorInfo.reason and REST "reason"). Codes are only ever added: append
// new ones here, never edit or remove a line.
var sdkErrorReasons = map[int32]string{
	1:  "CREDENTIALS_REQUIRED",
	2:  "INSTALL_TOKEN_REQUIRED",
	3:  "INSTALL_TOKEN_INVALID",
	4:  "INSTALL_EXISTS",
	5:  "INSTALL_MISMATCH",
	6:  "APP_UNKNOWN",
	7:  "APP_MISMATCH",
	8:  "ORIGIN_REFUSED",
	9:  "IDENTITY_TOKEN_REFUSED",
	10: "RATE_LIMITED",
}

// TestSdkErrorReasons pins every SdkErrorReason's number and wire string, and
// that each wire string is a valid AIP-193 ErrorInfo reason, so a code shipped
// app binaries decide on can't drift.
func TestSdkErrorReasons(t *testing.T) {
	values := snsv1.SdkErrorReason(0).Descriptor().Values()
	if v := values.ByNumber(0); v == nil || v.Name() != "SDK_ERROR_REASON_UNSPECIFIED" {
		t.Fatal("SdkErrorReason 0 must be SDK_ERROR_REASON_UNSPECIFIED")
	}
	for num, code := range sdkErrorReasons {
		v := values.ByNumber(protoreflect.EnumNumber(num))
		if v == nil || string(v.Name()) != "SDK_ERROR_REASON_"+code {
			t.Errorf("SdkErrorReason %d must stay SDK_ERROR_REASON_%s", num, code)
		}
	}
	for i := 0; i < values.Len(); i++ {
		v := values.Get(i)
		if v.Number() == 0 {
			continue
		}
		code, ok := strings.CutPrefix(string(v.Name()), "SDK_ERROR_REASON_")
		if !ok || !aip193Reason.MatchString(code) || len(code) > 63 {
			t.Errorf("%s: the wire code %q is not a valid ErrorInfo reason", v.Name(), code)
		}
		if _, pinned := sdkErrorReasons[int32(v.Number())]; !pinned {
			t.Errorf("%s (%d) is not in sdkErrorReasons: add it there and to AGENTS.md", v.Name(), v.Number())
		}
	}
}

// aip193Reason is google.rpc.ErrorInfo's reason format.
var aip193Reason = regexp.MustCompile(`^[A-Z][A-Z0-9_]+[A-Z0-9]$`)
