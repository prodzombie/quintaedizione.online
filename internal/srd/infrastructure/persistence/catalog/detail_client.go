package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"

	_ "github.com/prodzombie/quintaedizione.api/api/proto/abilities/v1"
	_ "github.com/prodzombie/quintaedizione.api/api/proto/alignments/v1"
	_ "github.com/prodzombie/quintaedizione.api/api/proto/ancestry/v1"
	_ "github.com/prodzombie/quintaedizione.api/api/proto/backgrounds/v1"
	_ "github.com/prodzombie/quintaedizione.api/api/proto/classes/v1"
	_ "github.com/prodzombie/quintaedizione.api/api/proto/conditions/v1"
	_ "github.com/prodzombie/quintaedizione.api/api/proto/damagetypes/v1"
	_ "github.com/prodzombie/quintaedizione.api/api/proto/equipment/v1"
	_ "github.com/prodzombie/quintaedizione.api/api/proto/feats/v1"
	_ "github.com/prodzombie/quintaedizione.api/api/proto/languages/v1"
	_ "github.com/prodzombie/quintaedizione.api/api/proto/magicitems/v1"
	_ "github.com/prodzombie/quintaedizione.api/api/proto/monsters/v1"
	monstersv1 "github.com/prodzombie/quintaedizione.api/api/proto/monsters/v1"
	_ "github.com/prodzombie/quintaedizione.api/api/proto/poisons/v1"
	_ "github.com/prodzombie/quintaedizione.api/api/proto/proficiencies/v1"
	_ "github.com/prodzombie/quintaedizione.api/api/proto/rules/v1"
	_ "github.com/prodzombie/quintaedizione.api/api/proto/spells/v1"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
)

var detailMethods = map[string]struct {
	service  string
	method   string
	request  string
	response string
	entity   string
}{
	"ability-scores": {"abilities.v1.AbilitiesService", "GetAbilityScore", "abilities.v1.GetAbilityScoreRequest", "abilities.v1.GetAbilityScoreResponse", "abilityScore"},
	"alignments":     {"alignments.v1.AlignmentsService", "GetAlignment", "alignments.v1.GetAlignmentRequest", "alignments.v1.GetAlignmentResponse", "alignment"},
	"backgrounds":    {"backgrounds.v1.BackgroundsService", "GetBackground", "backgrounds.v1.GetBackgroundRequest", "backgrounds.v1.GetBackgroundResponse", "background"},
	"classes":        {"classes.v1.ClassesService", "GetClass", "classes.v1.GetClassRequest", "classes.v1.GetClassResponse", "class"},
	"conditions":     {"conditions.v1.ConditionsService", "GetCondition", "conditions.v1.GetConditionRequest", "conditions.v1.GetConditionResponse", "condition"},
	"damage-types":   {"damagetypes.v1.DamageTypesService", "GetDamageType", "damagetypes.v1.GetDamageTypeRequest", "damagetypes.v1.GetDamageTypeResponse", "damageType"},
	"equipment":      {"equipment.v1.EquipmentService", "GetEquipment", "equipment.v1.GetEquipmentRequest", "equipment.v1.GetEquipmentResponse", "equipment"},
	"feats":          {"feats.v1.FeatsService", "GetFeat", "feats.v1.GetFeatRequest", "feats.v1.GetFeatResponse", "feat"},
	"languages":      {"languages.v1.LanguagesService", "GetLanguage", "languages.v1.GetLanguageRequest", "languages.v1.GetLanguageResponse", "language"},
	"magic-items":    {"magicitems.v1.MagicItemsService", "GetMagicItem", "magicitems.v1.GetMagicItemRequest", "magicitems.v1.GetMagicItemResponse", "magicItem"},
	"monsters":       {"monsters.v1.MonstersService", "GetMonster", "monsters.v1.GetMonsterRequest", "monsters.v1.GetMonsterResponse", "monster"},
	"poisons":        {"poisons.v1.PoisonsService", "GetPoison", "poisons.v1.GetPoisonRequest", "poisons.v1.GetPoisonResponse", "poison"},
	"proficiencies":  {"proficiencies.v1.ProficienciesService", "GetProficiency", "proficiencies.v1.GetProficiencyRequest", "proficiencies.v1.GetProficiencyResponse", "proficiency"},
	"races":          {"ancestry.v1.AncestryService", "GetRace", "ancestry.v1.GetRaceRequest", "ancestry.v1.GetRaceResponse", "race"},
	"rules":          {"rules.v1.RulesService", "GetRule", "rules.v1.GetRuleRequest", "rules.v1.GetRuleResponse", "rule"},
	"skills":         {"abilities.v1.AbilitiesService", "GetSkill", "abilities.v1.GetSkillRequest", "abilities.v1.GetSkillResponse", "skill"},
	"spells":         {"spells.v1.SpellsService", "GetSpell", "spells.v1.GetSpellRequest", "spells.v1.GetSpellResponse", "spell"},
	"species":        {"ancestry.v1.AncestryService", "GetSpecies", "ancestry.v1.GetSpeciesRequest", "ancestry.v1.GetSpeciesResponse", "species"},
	"subclasses":     {"classes.v1.ClassesService", "GetSubclass", "classes.v1.GetSubclassRequest", "classes.v1.GetSubclassResponse", "subclass"},
}

type Detail struct {
	ResourceType string           `json:"resource_type"`
	Slug         string           `json:"slug"`
	Name         string           `json:"name"`
	Fields       map[string]any   `json:"fields"`
	Monster      *MonsterResource `json:"monster,omitempty"`
	Complete     bool             `json:"complete"`
}

type MonsterResource struct {
	Slug                  string              `json:"slug"`
	Name                  string              `json:"name"`
	Size                  string              `json:"size"`
	SwimSpeed             string              `json:"swimSpeed"`
	Type                  string              `json:"type"`
	ChallengeRating       float64             `json:"challengeRating"`
	XP                    jsonInt64           `json:"xp"`
	HitPoints             int32               `json:"hitPoints"`
	HitPointsRoll         string              `json:"hitPointsRoll"`
	ArmorClass            []MonsterArmorClass `json:"armorClass"`
	Speed                 *MonsterSpeed       `json:"speed"`
	DamageResistances     []string            `json:"damageResistances"`
	DamageVulnerabilities []string            `json:"damageVulnerabilities"`
	DamageImmunities      []string            `json:"damageImmunities"`
	HasCombatStats        bool                `json:"-"`
	RawJSON               json.RawMessage     `json:"-"`
}

type jsonInt64 int64

func (value *jsonInt64) UnmarshalJSON(encoded []byte) error {
	var text string
	if len(encoded) > 0 && encoded[0] == '"' {
		if err := json.Unmarshal(encoded, &text); err != nil {
			return err
		}
	} else {
		text = string(encoded)
	}
	parsed, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		return err
	}
	*value = jsonInt64(parsed)
	return nil
}

type MonsterArmorClass struct {
	Value       int32  `json:"value"`
	Type        string `json:"type"`
	Description string `json:"description"`
}

type MonsterSpeed struct {
	Walk   string `json:"walk"`
	Fly    string `json:"fly"`
	Swim   string `json:"swim"`
	Climb  string `json:"climb"`
	Burrow string `json:"burrow"`
}

type monsterCombatScalarProperties interface {
	GetType() string
	GetChallengeRating() float64
	GetXp() int64
	GetHitPoints() int32
	GetHitPointsRoll() string
}

func (c *SearchClient) GetDetail(ctx context.Context, resourceType, slug, classSlug string) (Detail, error) {
	if resourceType == "monsters" {
		resource, err := c.GetMonster(ctx, slug)
		if err != nil {
			return Detail{}, err
		}
		return Detail{ResourceType: resourceType, Slug: resource.Slug, Name: resource.Name, Monster: resource, Complete: resource.HasCombatStats}, nil
	}
	method, ok := detailMethods[resourceType]
	if !ok {
		return Detail{}, fmt.Errorf("catalog detail type %q is unsupported", resourceType)
	}
	requestType, err := protoregistry.GlobalTypes.FindMessageByName(protoreflect.FullName(method.request))
	if err != nil {
		return Detail{}, err
	}
	request := requestType.New().Interface()
	requestFields := request.ProtoReflect().Descriptor().Fields()
	slugField := requestFields.ByName("slug")
	if slugField == nil {
		return Detail{}, errors.New("catalog detail request has no slug field")
	}
	request.ProtoReflect().Set(slugField, protoreflect.ValueOfString(slug))
	if classSlug != "" {
		classField := requestFields.ByName("class_slug")
		if classField == nil {
			return Detail{}, errors.New("catalog detail request does not accept a class slug")
		}
		request.ProtoReflect().Set(classField, protoreflect.ValueOfString(classSlug))
	}
	responseType, err := protoregistry.GlobalTypes.FindMessageByName(protoreflect.FullName(method.response))
	if err != nil {
		return Detail{}, err
	}
	response := responseType.New().Interface()
	ctx = metadataForCatalog(ctx, c.apiKey)
	if err := c.connection.Invoke(ctx, "/"+method.service+"/"+method.method, request, response); err != nil {
		return Detail{}, err
	}
	encoded, err := protojson.Marshal(response)
	if err != nil {
		return Detail{}, err
	}
	var envelope map[string]any
	if err := json.Unmarshal(encoded, &envelope); err != nil {
		return Detail{}, err
	}
	return detailFromEnvelope(resourceType, method.entity, envelope)
}

func (c *SearchClient) GetMonster(ctx context.Context, slug string) (*MonsterResource, error) {
	response, err := monstersv1.NewMonstersServiceClient(c.connection).GetMonster(
		metadataForCatalog(ctx, c.apiKey),
		&monstersv1.GetMonsterRequest{Slug: slug},
	)
	if err != nil {
		return nil, err
	}
	if response.GetMonster() == nil {
		return nil, errors.New("catalog monster response is empty")
	}
	resource := response.GetMonster()
	encoded, err := protojson.Marshal(resource)
	if err != nil {
		return nil, err
	}
	view := &MonsterResource{Slug: resource.GetSlug(), Name: resource.GetName(), Size: resource.GetSize(), SwimSpeed: resource.GetSwimSpeed(), RawJSON: encoded}
	properties, ok := any(resource).(monsterCombatScalarProperties)
	if !ok {
		return view, nil
	}
	view.Type = properties.GetType()
	view.ChallengeRating = properties.GetChallengeRating()
	view.XP = jsonInt64(properties.GetXp())
	view.HitPoints = properties.GetHitPoints()
	view.HitPointsRoll = properties.GetHitPointsRoll()
	if view.Type == "" || view.HitPoints <= 0 {
		return view, nil
	}
	if err := json.Unmarshal(encoded, view); err != nil {
		return nil, err
	}
	view.HasCombatStats = true
	return view, nil
}

func detailFromEnvelope(resourceType, entity string, envelope map[string]any) (Detail, error) {
	fields, ok := envelope[entity].(map[string]any)
	if !ok {
		return Detail{}, errors.New("catalog detail response is empty")
	}
	name, _ := fields["name"].(string)
	returnedSlug, _ := fields["slug"].(string)
	return Detail{ResourceType: resourceType, Slug: returnedSlug, Name: name, Fields: fields}, nil
}

func metadataForCatalog(ctx context.Context, apiKey string) context.Context {
	ctx = metadata.AppendToOutgoingContext(ctx, "accept-language", "it")
	if apiKey != "" {
		ctx = metadata.AppendToOutgoingContext(ctx, "x-api-key", apiKey)
	}
	return ctx
}

func SupportsTypedMonsterCombatStats() bool {
	resourceType, err := protoregistry.GlobalTypes.FindMessageByName(protoreflect.FullName("monsters.v1.Monster"))
	if err != nil {
		return false
	}
	fields := resourceType.Descriptor().Fields()
	for _, name := range []protoreflect.Name{"type", "challenge_rating", "xp", "hit_points"} {
		if fields.ByName(name) == nil {
			return false
		}
	}
	return true
}
