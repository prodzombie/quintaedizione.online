package web

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
)

func TestItalianLabelsCoverCatalogDetailFields(t *testing.T) {
	seen := map[protoreflect.FullName]bool{}
	missing := map[string]bool{}
	var visit func(protoreflect.MessageDescriptor)
	visit = func(message protoreflect.MessageDescriptor) {
		if message == nil || seen[message.FullName()] {
			return
		}
		seen[message.FullName()] = true
		fields := message.Fields()
		for i := 0; i < fields.Len(); i++ {
			field := fields.Get(i)
			key := field.JSONName()
			if key != "slug" && key != "name" && catalogFieldLabels[key] == "" {
				missing[key] = true
			}
			if field.IsMap() {
				field = field.MapValue()
			}
			visit(field.Message())
		}
	}

	// Each Get response wraps one catalog entry. Walk the published schema
	// so less common fields are checked even when an SRD fixture omits them.
	entries := 0
	protoregistry.GlobalTypes.RangeMessages(func(mt protoreflect.MessageType) bool {
		msg := mt.Descriptor()
		name := string(msg.Name())
		if strings.HasPrefix(name, "Get") && strings.HasSuffix(name, "Response") && msg.Fields().Len() == 1 {
			field := msg.Fields().Get(0).Message()
			if field != nil && field.Fields().ByName("slug") != nil && field.Fields().ByName("name") != nil {
				visit(field)
				entries++
			}
		}
		return true
	})
	if entries != len(catalogResourceLabels) {
		t.Errorf("checked %d details, want %d", entries, len(catalogResourceLabels))
	}
	keys := slices.Sorted(maps.Keys(missing))
	if len(keys) > 0 {
		t.Errorf("missing Italian labels for %s", strings.Join(keys, ", "))
	}
}
