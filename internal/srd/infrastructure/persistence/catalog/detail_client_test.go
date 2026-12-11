package catalog

import (
	"context"
	"encoding/json"
	"net"
	"testing"

	spellsv1 "github.com/prodzombie/quintaedizione.api/api/proto/spells/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

type spellDetailServer struct {
	spellsv1.UnimplementedSpellsServiceServer
	slug     string
	language string
}

func (s *spellDetailServer) GetSpell(ctx context.Context, req *spellsv1.GetSpellRequest) (*spellsv1.GetSpellResponse, error) {
	s.slug = req.GetSlug()
	if md, ok := metadata.FromIncomingContext(ctx); ok {
		s.language = md.Get("accept-language")[0]
	}
	return &spellsv1.GetSpellResponse{Spell: &spellsv1.Spell{
		Slug:       req.GetSlug(),
		Name:       "Palla di fuoco",
		Range:      "45 m",
		SchoolSlug: "evocation",
	}}, nil
}

func TestGetDetailFetchesLocalizedSpellAndMarksPartialData(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := &spellDetailServer{}
	grpcServer := grpc.NewServer()
	spellsv1.RegisterSpellsServiceServer(grpcServer, server)
	go grpcServer.Serve(listener)
	defer grpcServer.Stop()

	client, err := NewSearchClient(context.Background(), listener.Addr().String(), SearchClientOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	detail, err := client.GetDetail(context.Background(), "spells", "fireball", "")
	if err != nil {
		t.Fatal(err)
	}
	if server.slug != "fireball" || server.language != "it" {
		t.Fatalf("server received slug=%q language=%q", server.slug, server.language)
	}
	if detail.Name != "Palla di fuoco" || detail.Fields["range"] != "45 m" || detail.Complete {
		t.Fatalf("unexpected detail: %#v", detail)
	}
}

func TestDetailFromEnvelopePrefersCompleteAPIObject(t *testing.T) {
	var envelope map[string]any
	encoded := []byte(`{"spell":{"slug":"fireball","name":"Palla di fuoco","range":"45 m"},"fullDetail":{"slug":"fireball","name":"Palla di fuoco","descriptionParagraphs":["Primo paragrafo","Secondo paragrafo"],"components":{"verbal":false,"material":true},"level":0}}`)
	if err := json.Unmarshal(encoded, &envelope); err != nil {
		t.Fatal(err)
	}

	detail, err := detailFromEnvelope("spells", "spell", envelope)
	if err != nil {
		t.Fatal(err)
	}
	if !detail.Complete {
		t.Fatal("detail should be complete when fullDetail is present")
	}
	if len(detail.Fields) != 5 || detail.Fields["level"] != float64(0) {
		t.Fatalf("complete fields were not preserved: %#v", detail.Fields)
	}
	if paragraphs, ok := detail.Fields["descriptionParagraphs"].([]any); !ok || len(paragraphs) != 2 {
		t.Fatalf("description paragraphs were not preserved: %#v", detail.Fields["descriptionParagraphs"])
	}
	components, ok := detail.Fields["components"].(map[string]any)
	if !ok || components["verbal"] != false || components["material"] != true {
		t.Fatalf("nested false/true values were not preserved: %#v", detail.Fields["components"])
	}
}
