package form

import (
	"net/url"
	"testing"
	"time"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/dynamicpb"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
	"google.golang.org/protobuf/types/known/timestamppb"
	"google.golang.org/protobuf/types/known/wrapperspb"

	"github.com/go-kratos/kratos/v3/internal/testdata/binding"
	"github.com/go-kratos/kratos/v3/internal/testdata/complex"
)

func TestEncodeValues(t *testing.T) {
	in := &complex.Complex{
		Id:          2233,
		NoOne:       "2233",
		Simple:      &complex.Simple{Component: "5566"},
		Strings:     []string{"3344", "5566"},
		B:           true,
		Sex:         complex.Sex_woman,
		Age:         18,
		A:           19,
		Count:       3,
		Price:       11.23,
		D:           22.22,
		Byte:        []byte("123"),
		Map:         map[string]string{"kratos": "https://go-kratos.dev/", "kratos_start": "https://go-kratos.dev/docs/getting-started/start/"},
		MapInt64Key: map[int64]string{1: "kratos", 2: "go-zero"},

		Timestamp: timestamppb.New(time.Date(1970, 1, 1, 0, 0, 20, 2, time.UTC)),
		Duration:  &durationpb.Duration{Seconds: 120, Nanos: 22},
		Field:     &fieldmaskpb.FieldMask{Paths: []string{"1", "2"}},
		Double:    &wrapperspb.DoubleValue{Value: 12.33},
		Float:     &wrapperspb.FloatValue{Value: 12.34},
		Int64:     &wrapperspb.Int64Value{Value: 64},
		Int32:     &wrapperspb.Int32Value{Value: 32},
		Uint64:    &wrapperspb.UInt64Value{Value: 64},
		Uint32:    &wrapperspb.UInt32Value{Value: 32},
		Bool:      &wrapperspb.BoolValue{Value: false},
		String_:   &wrapperspb.StringValue{Value: "go-kratos"},
		Bytes:     &wrapperspb.BytesValue{Value: []byte("123")},
	}
	query, err := EncodeValues(in)
	if err != nil {
		t.Fatal(err)
	}
	want := "a=19&age=18&b=true&bool=false&byte=MTIz&bytes=MTIz&count=3&d=22.22&double=12.33&duration=2m0.000000022s&field=1%2C2&float=12.34&id=2233&int32=32&int64=64&map%5Bkratos%5D=https%3A%2F%2Fgo-kratos.dev%2F&map%5Bkratos_start%5D=https%3A%2F%2Fgo-kratos.dev%2Fdocs%2Fgetting-started%2Fstart%2F&map_int64_key%5B1%5D=kratos&map_int64_key%5B2%5D=go-zero&numberOne=2233&price=11.23&sex=woman&string=go-kratos&strings=3344&strings=5566&timestamp=1970-01-01T00%3A00%3A20.000000002Z&uint32=32&uint64=64&very_simple.component=5566" // nolint:lll
	if got := query.Encode(); want != got {
		t.Errorf("\nwant: %s, \ngot: %s", want, got)
	}
}

func TestTimestampRoundTrip(t *testing.T) {
	for _, zone := range []struct {
		name   string
		offset int
	}{
		{"UTC+8", 8 * 60 * 60},
		{"UTC-7", -7 * 60 * 60},
	} {
		t.Run(zone.name, func(t *testing.T) {
			previous := time.Local
			time.Local = time.FixedZone(zone.name, zone.offset)
			t.Cleanup(func() { time.Local = previous })
			want := &complex.Complex{Timestamp: timestamppb.New(time.Date(2026, 10, 1, 23, 30, 0, 123456789, time.UTC))}
			values, err := EncodeValues(want)
			if err != nil {
				t.Fatal(err)
			}
			got := &complex.Complex{}
			if err := DecodeValues(got, values); err != nil {
				t.Fatal(err)
			}
			if !proto.Equal(got.Timestamp, want.Timestamp) {
				t.Fatalf("timestamp round trip = %v, want %v (query %q)", got.Timestamp.AsTime(), want.Timestamp.AsTime(), values.Get("timestamp"))
			}
		})
	}
}

func TestTimestampBounds(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  string
	}{
		{"0001-01-01T01:00:00+01:00", "0001-01-01T00:00:00Z"},
		{"9999-12-31T22:59:59.999999999-01:00", "9999-12-31T23:59:59.999999999Z"},
	} {
		msg := &complex.Complex{}
		if err := DecodeValues(msg, url.Values{"timestamp": {tc.input}}); err != nil {
			t.Fatal(err)
		}
		values, err := EncodeValues(msg)
		if err != nil || values.Get("timestamp") != tc.want {
			t.Errorf("round trip of %q = %v, %v, want %q", tc.input, values, err, tc.want)
		}
	}
}

func TestEncodeValuesInvalidTimestamp(t *testing.T) {
	for _, ts := range []*timestamppb.Timestamp{
		{Seconds: -62135596801, Nanos: 999999999},
		{Seconds: 253402300800},
		{Nanos: -1},
		{Nanos: 1000000000},
	} {
		values, err := EncodeValues(&complex.Complex{Timestamp: ts})
		if err == nil || len(values) != 0 {
			t.Errorf("EncodeValues(%v) = %v, %v, want an error and no timestamp fields", ts, values, err)
		}
	}
}

func TestEncodeValuesTimestampMap(t *testing.T) {
	// Use a copy of Complex with a map<string, google.protobuf.Timestamp> field.
	desc := (&complex.Complex{}).ProtoReflect().Descriptor()
	file := protodesc.ToFileDescriptorProto(desc.ParentFile())
	field := desc.Fields().ByName("map")
	entry := file.MessageType[desc.Index()].NestedType[field.Message().Index()]
	value := entry.Field[field.MapValue().Index()]
	timestamp := protodesc.ToFieldDescriptorProto(desc.Fields().ByName("timestamp"))
	value.Type, value.TypeName = timestamp.Type, timestamp.TypeName
	fd, err := protodesc.NewFile(file, protoregistry.GlobalFiles)
	if err != nil {
		t.Fatal(err)
	}
	msg := dynamicpb.NewMessage(fd.Messages().ByName(desc.Name()))
	times := msg.Mutable(msg.Descriptor().Fields().ByName(field.Name())).Map()
	key := protoreflect.ValueOfString("start").MapKey()
	for _, ts := range []*timestamppb.Timestamp{{}, {Seconds: 253402300800}} {
		times.Set(key, protoreflect.ValueOfMessage(ts.ProtoReflect()))
		values, err := EncodeValues(msg)
		if ts.IsValid() {
			if err != nil || values.Get("map[start]") != "1970-01-01T00:00:00Z" {
				t.Errorf("valid timestamp map = %v, %v", values, err)
			}
		} else if err == nil {
			t.Errorf("expected timestamp map error, got %v", values)
		}
	}
}

func TestDecodeValuesInvalidTimestamp(t *testing.T) {
	for _, input := range []string{
		"0000-12-31T23:59:59.999999999Z",
		"0001-01-01T00:00:00+01:00",
		"9999-12-31T23:59:59-01:00",
	} {
		msg := &complex.Complex{}
		err := DecodeValues(msg, url.Values{"timestamp": {input}})
		if err == nil || msg.Timestamp != nil {
			t.Errorf("DecodeValues(%q) = %v, %v, want an error and no timestamp", input, msg.Timestamp, err)
		}
	}
}

func TestFieldMaskEncodingPreservesRequest(t *testing.T) {
	request := &binding.HelloRequest{
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"opt_string", "sub.name"}},
	}
	for _, query := range []bool{false, true} {
		input := proto.Clone(request)
		if query {
			values, err := EncodeValues(input)
			if err != nil {
				t.Fatal(err)
			}
			if got := values.Get("updateMask"); got != "optString,sub.name" {
				t.Fatalf("FieldMask query = %q", got)
			}
		} else if got := EncodeFieldMask(input.ProtoReflect()); got != "updateMask=optString,sub.name" {
			t.Fatalf("FieldMask = %q", got)
		}
		if !proto.Equal(input, request) {
			t.Fatalf("FieldMask encoding mutated the request: %v", input)
		}
		if _, err := protojson.Marshal(input); err != nil {
			t.Fatalf("request can no longer be encoded as ProtoJSON: %v", err)
		}
	}
}

func TestJsonCamelCase(t *testing.T) {
	tests := []struct {
		camelCase string
		snakeCase string
	}{
		{
			"userId", "user_id",
		},
		{
			"user", "user",
		},
		{
			"userIdAndUsername", "user_id_and_username",
		},
		{
			"", "",
		},
	}
	for _, test := range tests {
		t.Run(test.snakeCase, func(t *testing.T) {
			camel := jsonCamelCase(test.snakeCase)
			if camel != test.camelCase {
				t.Errorf("want: %s, got: %s", test.camelCase, camel)
			}
		})
	}
}

func TestIsASCIILower(t *testing.T) {
	tests := []struct {
		b     byte
		lower bool
	}{
		{
			'A', false,
		},
		{
			'a', true,
		},
		{
			',', false,
		},
		{
			'1', false,
		},
		{
			' ', false,
		},
	}
	for _, test := range tests {
		t.Run(string(test.b), func(t *testing.T) {
			lower := isASCIILower(test.b)
			if test.lower != lower {
				t.Errorf("'%s' is not ascii lower", string(test.b))
			}
		})
	}
}
