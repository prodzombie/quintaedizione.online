package catalog

import (
	"context"
	"encoding/json"
	"net"
	"testing"

	monstersv1 "github.com/prodzombie/quintaedizione.api/api/proto/monsters/v1"
	spellsv1 "github.com/prodzombie/quintaedizione.api/api/proto/spells/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
)

type spellDetailServer struct {
	spellsv1.UnimplementedSpellsServiceServer
	slug     string
	language string
}

type typedMonsterServer struct {
	monstersv1.UnimplementedMonstersServiceServer
	gotSlug string
}

func (s *typedMonsterServer) GetMonster(_ context.Context, req *monstersv1.GetMonsterRequest) (*monstersv1.GetMonsterResponse, error) {
	s.gotSlug = req.GetSlug()
	resource := &monstersv1.Monster{
		Slug: req.GetSlug(),
		Name: "Ghoul",
		Size: "Media",
	}
	fields := resource.ProtoReflect().Descriptor().Fields()
	set := func(name protoreflect.Name, value protoreflect.Value) {
		if field := fields.ByName(name); field != nil {
			resource.ProtoReflect().Set(field, value)
		}
	}
	set("type", protoreflect.ValueOfString("undead"))
	set("challenge_rating", protoreflect.ValueOfFloat64(1))
	set("xp", protoreflect.ValueOfInt64(200))
	set("hit_points", protoreflect.ValueOfInt32(22))
	appendString := func(name protoreflect.Name, value string) {
		if field := fields.ByName(name); field != nil {
			resource.ProtoReflect().Mutable(field).List().Append(protoreflect.ValueOfString(value))
		}
	}
	appendString("damage_resistances", "necrotic")
	appendString("damage_immunities", "poison")
	appendString("damage_vulnerabilities", "radiant")
	return &monstersv1.GetMonsterResponse{Monster: resource}, nil
}

type pagedMonsterServer struct {
	monstersv1.UnimplementedMonstersServiceServer
	tokens    []string
	languages []string
	apiKeys   []string
}

func (s *pagedMonsterServer) ListMonsters(ctx context.Context, req *monstersv1.ListMonstersRequest) (*monstersv1.ListMonstersResponse, error) {
	s.tokens = append(s.tokens, req.GetPageToken())
	md, _ := metadata.FromIncomingContext(ctx)
	s.languages = append(s.languages, md.Get("accept-language")[0])
	s.apiKeys = append(s.apiKeys, md.Get("x-api-key")[0])
	if req.GetPageToken() == "" {
		return &monstersv1.ListMonstersResponse{
			Items:         []*monstersv1.MonsterSummary{{Slug: "aboleth", Name: "Aboleth"}},
			NextPageToken: "second-page",
		}, nil
	}
	return &monstersv1.ListMonstersResponse{Items: []*monstersv1.MonsterSummary{{Slug: "vampiro", Name: "Vampiro"}}}, nil
}

func TestListMonstersReadsEveryPageWithItalianMetadata(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := &pagedMonsterServer{}
	grpcServer := grpc.NewServer()
	monstersv1.RegisterMonstersServiceServer(grpcServer, server)
	go grpcServer.Serve(listener)
	defer grpcServer.Stop()

	client, err := NewSearchClient(context.Background(), listener.Addr().String(), SearchClientOptions{APIKey: "fixture-key"})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	got, err := client.ListMonsters(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Slug != "aboleth" || got[1].Slug != "vampiro" {
		t.Fatalf("ListMonsters = %#v, want both pages in API order", got)
	}
	if len(server.tokens) != 2 || server.tokens[0] != "" || server.tokens[1] != "second-page" {
		t.Fatalf("page tokens = %#v", server.tokens)
	}
	for i := range server.tokens {
		if server.languages[i] != "it" || server.apiKeys[i] != "fixture-key" {
			t.Fatalf("page %d metadata = language %q, api key %q", i, server.languages[i], server.apiKeys[i])
		}
	}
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

func TestGetMonsterReturnsTypedCombatProperties(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := &typedMonsterServer{}
	grpcServer := grpc.NewServer()
	monstersv1.RegisterMonstersServiceServer(grpcServer, server)
	go grpcServer.Serve(listener)
	defer grpcServer.Stop()

	client, err := NewSearchClient(context.Background(), listener.Addr().String(), SearchClientOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	got, err := client.GetMonster(context.Background(), "ghoul")
	if err != nil {
		t.Fatal(err)
	}
	if server.gotSlug != "ghoul" || got.Slug != "ghoul" || got.Name != "Ghoul" || got.Size != "Media" {
		t.Fatalf("GetMonster = %#v, request slug %q", got, server.gotSlug)
	}
	if got.HasCombatStats {
		if got.Type != "undead" || got.ChallengeRating != 1 || got.XP != 200 || got.HitPoints != 22 || got.DamageResistances[0] != "necrotic" || got.DamageImmunities[0] != "poison" || got.DamageVulnerabilities[0] != "radiant" {
			t.Fatalf("typed combat properties = %#v", got)
		}
	} else if got.Type != "" || got.XP != 0 {
		t.Fatalf("partial client populated unavailable combat properties: %#v", got)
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

func TestSupportsFullMonsterDetailMatchesRegisteredResponseDescriptor(t *testing.T) {
	messageType, err := protoregistry.GlobalTypes.FindMessageByName(protoreflect.FullName("monsters.v1.GetMonsterResponse"))
	if err != nil {
		t.Fatal(err)
	}
	want := messageType.Descriptor().Fields().ByName("full_detail") != nil
	if got := SupportsFullMonsterDetail(); got != want {
		t.Fatalf("SupportsFullMonsterDetail() = %t, descriptor support = %t", got, want)
	}
}
