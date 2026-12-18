package catalog

import (
	"context"
	"encoding/json"
	"net"
	"reflect"
	"testing"

	catalogv1 "github.com/prodzombie/quintaedizione.api/api/proto/catalog/v1"
	monstersv1 "github.com/prodzombie/quintaedizione.api/api/proto/monsters/v1"
	spellsv1 "github.com/prodzombie/quintaedizione.api/api/proto/spells/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

type spellDetailServer struct {
	spellsv1.UnimplementedSpellsServiceServer
	slug     string
	language string
	complete bool
}

type typedMonsterServer struct {
	monstersv1.UnimplementedMonstersServiceServer
	gotSlug string
	sparse  bool
}

func (s *typedMonsterServer) GetMonster(_ context.Context, req *monstersv1.GetMonsterRequest) (*monstersv1.GetMonsterResponse, error) {
	s.gotSlug = req.GetSlug()
	resource := &monstersv1.Monster{
		Slug: req.GetSlug(),
		Name: "Ghoul",
		Size: "Media",
	}
	if !s.sparse {
		resource.Type = "undead"
		resource.HitPoints = &monstersv1.Monster_HitPoints{Value: 22, Roll: proto.String("5d8")}
	}
	resource.Speed = &monstersv1.MonsterSpeed{Walk: "9 m", Swim: "6 m", Fly: "18 m", Climb: "3 m", Burrow: "1 m"}
	resource.ArmorClass = []*monstersv1.ArmorClass{
		{Value: 12, Type: "natural", Description: []string{"Primo", "Secondo"}},
		{Value: 15, Type: "armor"},
	}
	resource.ChallengeRating = 1
	resource.Xp = 200
	resource.DamageResistances = []string{"necrotic"}
	resource.DamageImmunities = []string{"poison"}
	resource.DamageVulnerabilities = []string{"radiant"}
	return &monstersv1.GetMonsterResponse{Monster: resource}, nil
}

func monsterFixture(t *testing.T, server *typedMonsterServer) *MonsterResource {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	grpcServer := grpc.NewServer()
	monstersv1.RegisterMonstersServiceServer(grpcServer, server)
	go grpcServer.Serve(listener)
	defer grpcServer.Stop()
	client, err := NewSearchClient(t.Context(), listener.Addr().String(), SearchClientOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	got, err := client.GetMonster(t.Context(), "ghoul")
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestGetMonsterReturnsOrderedArmorClasses(t *testing.T) {
	armor := monsterFixture(t, &typedMonsterServer{}).ArmorClass
	if len(armor) != 2 || armor[0].Value != 12 || armor[0].Type != "natural" || armor[1].Value != 15 || armor[1].Type != "armor" {
		t.Fatalf("armor classes = %+v", armor)
	}
}

func TestGetMonsterReturnsMovementModes(t *testing.T) {
	speed := monsterFixture(t, &typedMonsterServer{}).Speed
	if speed == nil || speed.Walk != "9 m" || speed.Swim != "6 m" || speed.Fly != "18 m" || speed.Climb != "3 m" || speed.Burrow != "1 m" {
		t.Fatalf("movement modes = %+v", speed)
	}
}

func TestGetMonsterMarksSparseTypedResponseUnavailable(t *testing.T) {
	got := monsterFixture(t, &typedMonsterServer{sparse: true})
	if got.HasCombatStats {
		t.Fatalf("sparse response was marked complete: %#v", got)
	}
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
	spell := &spellsv1.Spell{
		Slug:      req.GetSlug(),
		Name:      "Palla di fuoco",
		Targeting: &spellsv1.Targeting{Range: proto.String("45 m")},
		School:    &catalogv1.Reference{Slug: "evocation", Name: "Invocazione"},
	}
	if s.complete {
		spell.Casting = &spellsv1.Casting{Time: proto.String("1 azione"), Ritual: proto.Bool(false)}
		spell.Description = []string{"Primo paragrafo.", "Secondo paragrafo."}
		spell.HigherLevel = []string{"Un dado aggiuntivo."}
	}
	return &spellsv1.GetSpellResponse{Spell: spell}, nil
}

func spellFixture(t *testing.T, server *spellDetailServer) Detail {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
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
	return detail
}

func TestGetDetailFetchesLocalizedSpellAndMarksPartialData(t *testing.T) {
	server := &spellDetailServer{}
	detail := spellFixture(t, server)
	if server.slug != "fireball" || server.language != "it" {
		t.Fatalf("server received slug=%q language=%q", server.slug, server.language)
	}
	targeting, _ := detail.Fields["targeting"].(map[string]any)
	school, _ := detail.Fields["school"].(map[string]any)
	if detail.Name != "Palla di fuoco" || targeting["range"] != "45 m" || school["slug"] != "evocation" || detail.Complete {
		t.Fatalf("unexpected detail: %#v", detail)
	}
}

func TestGetMonsterReturnsTypedCombatProperties(t *testing.T) {
	server := &typedMonsterServer{}
	got := monsterFixture(t, server)
	if server.gotSlug != "ghoul" || got.Slug != "ghoul" || got.Name != "Ghoul" || got.Size != "Media" {
		t.Fatalf("GetMonster = %#v, request slug %q", got, server.gotSlug)
	}
	if !got.HasCombatStats || got.Type != "undead" || got.ChallengeRating != 1 || got.XP != 200 ||
		got.HitPoints != 22 || got.HitPointsRoll != "5d8" || got.DamageResistances[0] != "necrotic" ||
		got.DamageImmunities[0] != "poison" || got.DamageVulnerabilities[0] != "radiant" {
		t.Fatalf("typed combat properties = %#v", got)
	}
}

func TestCompleteSpellPreservesCastingAndParagraphs(t *testing.T) {
	detail := spellFixture(t, &spellDetailServer{complete: true})
	casting, _ := detail.Fields["casting"].(map[string]any)
	description, _ := detail.Fields["description"].([]any)
	higher, _ := detail.Fields["higherLevel"].([]any)
	if !detail.Complete || casting["time"] != "1 azione" || casting["ritual"] != false ||
		len(description) != 2 || description[1] != "Secondo paragrafo." ||
		len(higher) != 1 || higher[0] != "Un dado aggiuntivo." {
		t.Fatalf("complete spell = %+v", detail)
	}
}

func TestCompleteCatalogResources(t *testing.T) {
	for _, tc := range []struct {
		kind, method, field, entity string
	}{
		{"magic-items", "/magicitems.v1.MagicItemsService/GetMagicItem", "magicItem", `{"slug":"adamantine-armor","name":"Armatura adamantina","rarity":{"name":"Non comune"},"description":["Primo.","Secondo."]}`},
		{"classes", "/classes.v1.ClassesService/GetClass", "class", `{"slug":"barbarian","name":"Barbaro","hitDie":12,"progression":{"events":[{"type":"feature","level":1,"grants":{"featureIds":["rage"]}}],"features":[{"slug":"rage","name":"Ira","description":["Entra in ira."]}]}}`},
		{"classes", "/classes.v1.ClassesService/GetClass", "class", `{"slug":"warlock","name":"Warlock","hitDie":8,"progression":{"events":[{"type":"level","level":7,"proficiencyBonus":3,"spellcasting":{"cantripsKnown":3,"spellsKnown":8,"slots":[0,0,0,2]}}]}}`},
		{"subclasses", "/classes.v1.ClassesService/GetSubclass", "subclass", `{"slug":"berserker","name":"Berserker","class":{"slug":"barbarian","name":"Barbaro"},"progression":{"levels":[{"level":3,"features":[{"slug":"frenzy","name":"Frenesia"}]}]}}`},
		{"backgrounds", "/backgrounds.v1.BackgroundsService/GetBackground", "background", `{"slug":"acolyte","name":"Accolito","benefits":{"feature":{"name":"Rifugio","description":["Un tempio."]}}}`},
		{"feats", "/feats.v1.FeatsService/GetFeat", "feat", `{"slug":"grappler","name":"Lottatore","description":["Vantaggio."],"prerequisites":{"required":[{"abilityScore":{"slug":"str","name":"Forza"},"minimumScore":13}]}}`},
		{"races", "/ancestry.v1.AncestryService/GetRace", "race", `{"slug":"dwarf","name":"Nano","speed":25,"characteristics":{"size":"Media"}}`},
		{"species", "/ancestry.v1.AncestryService/GetSpecies", "species", `{"slug":"dragonborn","name":"Dragonide","speed":30,"traits":[{"slug":"darkvision","name":"Scurovisione"}]}`},
		{"equipment", "/equipment.v1.EquipmentService/GetEquipment", "equipment", `{"slug":"club","name":"Randello","weight":2,"cost":{"quantity":"1","unit":"ma"}}`},
		{"equipment-categories", "/equipment.v1.EquipmentService/GetEquipmentCategory", "category", `{"slug":"adventuring-gear","name":"Equipaggiamento","equipment":[{"kind":"equipment","reference":{"slug":"rope","name":"Corda"}}]}`},
		{"poisons", "/poisons.v1.PoisonsService/GetPoison", "poison", `{"slug":"assassins-blood","name":"Sangue dell'assassino","cost":"150","description":["Ingestione."]}`},
		{"proficiencies", "/proficiencies.v1.ProficienciesService/GetProficiency", "proficiency", `{"slug":"light-armor","name":"Armature leggere","subject":{"kind":"equipment-categories","reference":{"slug":"light-armor","name":"Armatura leggera"}}}`},
		{"ability-scores", "/abilities.v1.AbilitiesService/GetAbilityScore", "abilityScore", `{"slug":"str","name":"FOR","fullName":"Forza","skills":[{"slug":"athletics","name":"Atletica"}]}`},
		{"skills", "/abilities.v1.AbilitiesService/GetSkill", "skill", `{"slug":"acrobatics","name":"Acrobazia","abilityScore":{"slug":"dex","name":"DES"}}`},
		{"alignments", "/alignments.v1.AlignmentsService/GetAlignment", "alignment", `{"slug":"lawful-good","name":"Legale buono","abbreviation":"LB","description":["Segue la legge."]}`},
		{"languages", "/languages.v1.LanguagesService/GetLanguage", "language", `{"slug":"common","name":"Comune","isRare":false,"typicalSpeakers":["Umani"]}`},
		{"conditions", "/conditions.v1.ConditionsService/GetCondition", "condition", `{"slug":"blinded","name":"Accecato","description":["Primo.","Secondo."]}`},
		{"damage-types", "/damagetypes.v1.DamageTypesService/GetDamageType", "damageType", `{"slug":"acid","name":"Acido","description":["Corrosivo."]}`},
		{"rules", "/rules.v1.RulesService/GetRule", "rule", `{"slug":"combat","name":"Combattimento","navigation":{"children":[{"slug":"initiative","name":"Iniziativa"}]}}`},
		{"monsters", "/monsters.v1.MonstersService/GetMonster", "monster", `{"slug":"frog","name":"Rana","type":"beast","challengeRating":0,"xp":"0","hitPoints":{"value":1,"dice":"1d4"},"armorClass":[{"type":"natural","value":10,"description":["Primo.","Secondo."]}]}`},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			var want map[string]any
			if err := json.Unmarshal([]byte(tc.entity), &want); err != nil {
				t.Fatal(err)
			}
			slug := want["slug"].(string)
			var parent string
			if tc.kind == "subclasses" {
				parent = want["class"].(map[string]any)["slug"].(string)
			}
			calls := 0
			intercept := func(ctx context.Context, method string, req, reply any, _ *grpc.ClientConn, _ grpc.UnaryInvoker, _ ...grpc.CallOption) error {
				calls++
				md, _ := metadata.FromOutgoingContext(ctx)
				if method != tc.method || req.(interface{ GetSlug() string }).GetSlug() != slug ||
					!reflect.DeepEqual(md.Get("accept-language"), []string{"it"}) || !reflect.DeepEqual(md.Get("x-api-key"), []string{"fixture-key"}) {
					t.Fatalf("unexpected call %s %v, metadata %v", method, req, md)
				}
				if parent != "" && req.(interface{ GetClassSlug() string }).GetClassSlug() != parent {
					t.Fatalf("wrong subclass parent in %v", req)
				}
				return protojson.Unmarshal([]byte(`{"`+tc.field+`":`+tc.entity+`}`), reply.(proto.Message))
			}
			conn, err := grpc.NewClient("passthrough:///fixture", grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithUnaryInterceptor(intercept))
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			client := SearchClient{connection: conn, apiKey: "fixture-key"}
			got, err := client.GetDetail(t.Context(), tc.kind, slug, parent)
			if err != nil {
				t.Fatal(err)
			}
			if calls != 1 || !got.Complete || got.Name != want["name"] || got.Slug != slug || got.ResourceType != tc.kind || !reflect.DeepEqual(got.Fields, want) {
				t.Fatalf("%d calls, detail = %+v, want %s", calls, got, tc.entity)
			}
		})
	}
}
