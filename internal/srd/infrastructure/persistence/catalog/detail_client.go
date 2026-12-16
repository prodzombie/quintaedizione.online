package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	abilitiesv1 "github.com/prodzombie/quintaedizione.api/api/proto/abilities/v1"
	alignmentsv1 "github.com/prodzombie/quintaedizione.api/api/proto/alignments/v1"
	ancestryv1 "github.com/prodzombie/quintaedizione.api/api/proto/ancestry/v1"
	backgroundsv1 "github.com/prodzombie/quintaedizione.api/api/proto/backgrounds/v1"
	classesv1 "github.com/prodzombie/quintaedizione.api/api/proto/classes/v1"
	conditionsv1 "github.com/prodzombie/quintaedizione.api/api/proto/conditions/v1"
	damagetypesv1 "github.com/prodzombie/quintaedizione.api/api/proto/damagetypes/v1"
	equipmentv1 "github.com/prodzombie/quintaedizione.api/api/proto/equipment/v1"
	featsv1 "github.com/prodzombie/quintaedizione.api/api/proto/feats/v1"
	languagesv1 "github.com/prodzombie/quintaedizione.api/api/proto/languages/v1"
	magicitemsv1 "github.com/prodzombie/quintaedizione.api/api/proto/magicitems/v1"
	monstersv1 "github.com/prodzombie/quintaedizione.api/api/proto/monsters/v1"
	poisonsv1 "github.com/prodzombie/quintaedizione.api/api/proto/poisons/v1"
	proficienciesv1 "github.com/prodzombie/quintaedizione.api/api/proto/proficiencies/v1"
	_ "github.com/prodzombie/quintaedizione.api/api/proto/rules/v1"
	spellsv1 "github.com/prodzombie/quintaedizione.api/api/proto/spells/v1"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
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
	"monsters": {"monsters.v1.MonstersService", "GetMonster", "monsters.v1.GetMonsterRequest", "monsters.v1.GetMonsterResponse", "monster"},
	"rules":    {"rules.v1.RulesService", "GetRule", "rules.v1.GetRuleRequest", "rules.v1.GetRuleResponse", "rule"},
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
	Slug string `json:"slug"`
	Name string `json:"name"`
	Size string `json:"size"`

	Type                  string              `json:"type"`
	ChallengeRating       float64             `json:"challengeRating"`
	XP                    int64               `json:"xp"`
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

type MonsterArmorClass struct {
	Value int32  `json:"value"`
	Type  string `json:"type"`
}

type MonsterSpeed = monstersv1.MonsterSpeed

func (c *SearchClient) GetDetail(ctx context.Context, resourceType, slug, classSlug string) (Detail, error) {
	if resourceType == "monsters" {
		resource, err := c.GetMonster(ctx, slug)
		if err != nil {
			return Detail{}, err
		}
		return Detail{ResourceType: resourceType, Slug: resource.Slug, Name: resource.Name, Monster: resource, Complete: resource.HasCombatStats}, nil
	}
	if _, ok := detailMethods[resourceType]; ok {
		return c.partialDetail(ctx, resourceType, slug, classSlug)
	}
	resource, err := c.catalogResource(metadataForCatalog(ctx, c.apiKey), resourceType, slug, classSlug)
	if err != nil {
		return Detail{}, err
	}
	if resource.GetSlug() == "" || resource.GetSlug() != slug {
		return Detail{}, errors.New("catalog detail identity does not match request")
	}
	encoded, err := protojson.Marshal(resource)
	if err != nil {
		return Detail{}, err
	}
	var fields map[string]any
	if err := json.Unmarshal(encoded, &fields); err != nil {
		return Detail{}, err
	}
	complete := resource.GetName() != "" && len(fields) > 2
	if spell, ok := resource.(*spellsv1.Spell); ok {
		complete = complete && len(spell.GetDescription()) > 0
	}
	return Detail{ResourceType: resourceType, Slug: slug, Name: resource.GetName(), Fields: fields, Complete: complete}, nil
}

type catalogResource interface {
	proto.Message
	GetSlug() string
	GetName() string
}

func (c *SearchClient) catalogResource(ctx context.Context, resourceType, slug, classSlug string) (catalogResource, error) {
	if classSlug != "" && resourceType != "subclasses" {
		return nil, errors.New("catalog detail request does not accept a class slug")
	}
	switch resourceType {
	case "spells":
		response, err := spellsv1.NewSpellsServiceClient(c.connection).GetSpell(ctx, &spellsv1.GetSpellRequest{Slug: slug})
		return response.GetSpell(), err
	case "magic-items":
		response, err := magicitemsv1.NewMagicItemsServiceClient(c.connection).GetMagicItem(ctx, &magicitemsv1.GetMagicItemRequest{Slug: slug})
		return response.GetMagicItem(), err
	case "classes":
		response, err := classesv1.NewClassesServiceClient(c.connection).GetClass(ctx, &classesv1.GetClassRequest{Slug: slug})
		return response.GetClass(), err
	case "subclasses":
		response, err := classesv1.NewClassesServiceClient(c.connection).GetSubclass(ctx, &classesv1.GetSubclassRequest{Slug: slug, ClassSlug: classSlug})
		return response.GetSubclass(), err
	case "backgrounds":
		response, err := backgroundsv1.NewBackgroundsServiceClient(c.connection).GetBackground(ctx, &backgroundsv1.GetBackgroundRequest{Slug: slug})
		return response.GetBackground(), err
	case "feats":
		response, err := featsv1.NewFeatsServiceClient(c.connection).GetFeat(ctx, &featsv1.GetFeatRequest{Slug: slug})
		return response.GetFeat(), err
	case "races":
		response, err := ancestryv1.NewAncestryServiceClient(c.connection).GetRace(ctx, &ancestryv1.GetRaceRequest{Slug: slug})
		return response.GetRace(), err
	case "species":
		response, err := ancestryv1.NewAncestryServiceClient(c.connection).GetSpecies(ctx, &ancestryv1.GetSpeciesRequest{Slug: slug})
		return response.GetSpecies(), err
	case "equipment":
		response, err := equipmentv1.NewEquipmentServiceClient(c.connection).GetEquipment(ctx, &equipmentv1.GetEquipmentRequest{Slug: slug})
		return response.GetEquipment(), err
	case "equipment-categories":
		response, err := equipmentv1.NewEquipmentServiceClient(c.connection).GetEquipmentCategory(ctx, &equipmentv1.GetEquipmentCategoryRequest{Slug: slug})
		return response.GetCategory(), err
	case "poisons":
		response, err := poisonsv1.NewPoisonsServiceClient(c.connection).GetPoison(ctx, &poisonsv1.GetPoisonRequest{Slug: slug})
		return response.GetPoison(), err
	case "proficiencies":
		response, err := proficienciesv1.NewProficienciesServiceClient(c.connection).GetProficiency(ctx, &proficienciesv1.GetProficiencyRequest{Slug: slug})
		return response.GetProficiency(), err
	case "ability-scores":
		response, err := abilitiesv1.NewAbilitiesServiceClient(c.connection).GetAbilityScore(ctx, &abilitiesv1.GetAbilityScoreRequest{Slug: slug})
		return response.GetAbilityScore(), err
	case "skills":
		response, err := abilitiesv1.NewAbilitiesServiceClient(c.connection).GetSkill(ctx, &abilitiesv1.GetSkillRequest{Slug: slug})
		return response.GetSkill(), err
	case "alignments":
		response, err := alignmentsv1.NewAlignmentsServiceClient(c.connection).GetAlignment(ctx, &alignmentsv1.GetAlignmentRequest{Slug: slug})
		return response.GetAlignment(), err
	case "languages":
		response, err := languagesv1.NewLanguagesServiceClient(c.connection).GetLanguage(ctx, &languagesv1.GetLanguageRequest{Slug: slug})
		return response.GetLanguage(), err
	case "conditions":
		response, err := conditionsv1.NewConditionsServiceClient(c.connection).GetCondition(ctx, &conditionsv1.GetConditionRequest{Slug: slug})
		return response.GetCondition(), err
	case "damage-types":
		response, err := damagetypesv1.NewDamageTypesServiceClient(c.connection).GetDamageType(ctx, &damagetypesv1.GetDamageTypeRequest{Slug: slug})
		return response.GetDamageType(), err
	default:
		return nil, fmt.Errorf("catalog detail type %q is unsupported", resourceType)
	}
}

func (c *SearchClient) partialDetail(ctx context.Context, resourceType, slug, classSlug string) (Detail, error) {
	method := detailMethods[resourceType]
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
	armor := make([]MonsterArmorClass, 0, len(resource.GetArmorClass()))
	for _, entry := range resource.GetArmorClass() {
		armor = append(armor, MonsterArmorClass{Value: entry.GetValue(), Type: entry.GetType()})
	}
	hp := resource.GetHitPoints()
	return &MonsterResource{
		Slug: resource.GetSlug(), Name: resource.GetName(), Size: resource.GetSize(),
		Type: resource.GetType(), ChallengeRating: resource.GetChallengeRating(), XP: resource.GetXp(),
		HitPoints: hp.GetValue(), HitPointsRoll: hp.GetRoll(),
		ArmorClass:            armor,
		Speed:                 resource.GetSpeed(),
		DamageResistances:     resource.GetDamageResistances(),
		DamageVulnerabilities: resource.GetDamageVulnerabilities(),
		DamageImmunities:      resource.GetDamageImmunities(),
		HasCombatStats:        resource.GetType() != "" && hp.GetValue() > 0,
		RawJSON:               encoded,
	}, nil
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
