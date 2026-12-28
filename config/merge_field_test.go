package config

import (
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/dynamicpb"
)

type goBootstrap struct {
	ApplySchema bool `json:"apply_schema"`
}

func bootstrapDescriptor() protoreflect.MessageDescriptor {
	fd, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name:    proto.String("demo.proto"),
		Syntax:  proto.String("proto3"),
		Package: proto.String("demo"),
		MessageType: []*descriptorpb.DescriptorProto{{
			Name: proto.String("Bootstrap"),
			Field: []*descriptorpb.FieldDescriptorProto{{
				Name:     proto.String("apply_schema"),
				JsonName: proto.String("applySchema"),
				Number:   proto.Int32(1),
				Label:    descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
				Type:     descriptorpb.FieldDescriptorProto_TYPE_BOOL.Enum(),
			}},
		}},
	}, nil)
	if err != nil {
		panic(err)
	}
	return fd.Messages().ByName("Bootstrap")
}

func TestScanMixedProtoFieldSpellings(t *testing.T) {
	base := newYAMLSource("apply_schema: true\n")
	override := newYAMLSource("applySchema: false\n")

	c := New(WithSource(base, override))
	t.Cleanup(func() { _ = c.Close() })
	if err := c.Load(); err != nil {
		t.Fatal(err)
	}

	pm := dynamicpb.NewMessage(bootstrapDescriptor())
	if err := c.Scan(pm); err != nil {
		t.Fatalf("proto Scan: %v", err)
	}
	got := pm.Get(pm.Descriptor().Fields().ByName("apply_schema")).Bool()
	if got {
		t.Fatalf("proto apply_schema: got true, want false (overlay should win)")
	}

	var gs goBootstrap
	if err := c.Scan(&gs); err != nil {
		t.Fatalf("struct Scan: %v", err)
	}
	if gs.ApplySchema {
		t.Fatalf("struct apply_schema: got true, want false (overlay should win)")
	}
}

type yamlSource struct {
	body string
}

func newYAMLSource(body string) Source {
	return &yamlSource{body: body}
}

func (s *yamlSource) Load() ([]*KeyValue, error) {
	return []*KeyValue{{
		Key:    "config.yaml",
		Value:  []byte(s.body),
		Format: "yaml",
	}}, nil
}

func (s *yamlSource) Watch() (Watcher, error) {
	return &noopWatcher{}, nil
}

type noopWatcher struct{}

func (noopWatcher) Next() ([]*KeyValue, error) { return nil, nil }
func (noopWatcher) Stop() error                { return nil }
