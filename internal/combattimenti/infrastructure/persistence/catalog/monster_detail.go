package catalog

import (
	"strconv"
	"strings"

	"github.com/emiliopalmerini/quintaedizione.online/internal/combattimenti/domain/monster"
	catalogapi "github.com/emiliopalmerini/quintaedizione.online/internal/srd/infrastructure/persistence/catalog"
)

var creatureTypeLabels = map[string]string{
	"aberration": "Aberrazione", "beast": "Bestia", "celestial": "Celestiale",
	"construct": "Costrutto", "dragon": "Drago", "elemental": "Elementale",
	"fey": "Folletto", "fiend": "Immondo", "giant": "Gigante",
	"humanoid": "Umanoide", "monstrosity": "Mostruosità", "ooze": "Melma",
	"plant": "Vegetale", "swarm of tiny beasts": "Sciame", "swarm of tiny undead": "Sciame",
	"undead": "Non morto",
}

func monsterFromTypedResource(source string, resource *catalogapi.MonsterResource) monster.Monster {
	if resource == nil {
		return monster.Monster{}
	}
	typeName := resource.Type
	if label, ok := creatureTypeLabels[strings.ToLower(typeName)]; ok {
		typeName = label
	}
	return monster.Monster{
		ID:     resource.Slug,
		Source: source,
		Name:   resource.Name,
		Type:   typeName,
		Size:   resource.Size,
		CR:     formatChallengeRating(resource.ChallengeRating),
		XP:     int(resource.XP),
		HP:     formatTypedHitPoints(resource),
		AC:     formatTypedArmorClass(resource.ArmorClass),
		Speed:  formatTypedSpeed(resource.Speed),
	}
}

func formatChallengeRating(rating float64) string {
	if fraction, ok := map[float64]string{0.125: "1/8", 0.25: "1/4", 0.5: "1/2"}[rating]; ok {
		return fraction
	}
	return strconv.FormatFloat(rating, 'f', -1, 64)
}

func formatTypedHitPoints(resource *catalogapi.MonsterResource) string {
	if resource.HitPoints == 0 {
		return ""
	}
	hitPoints := strconv.FormatInt(int64(resource.HitPoints), 10)
	roll := resource.HitPointsRoll
	if roll != "" {
		return hitPoints + " (" + roll + ")"
	}
	return hitPoints
}

func formatTypedArmorClass(entries []catalogapi.MonsterArmorClass) string {
	formatted := make([]string, 0, len(entries))
	for _, entry := range entries {
		value := strconv.FormatInt(int64(entry.Value), 10)
		if value == "" {
			continue
		}
		if entry.Type == "natural" {
			value += " (armatura naturale)"
		}
		formatted = append(formatted, value)
	}
	return strings.Join(formatted, ", ")
}

func formatTypedSpeed(speed *catalogapi.MonsterSpeed) string {
	if speed == nil {
		return ""
	}
	parts := make([]string, 0, 5)
	for _, movement := range []struct{ value, label string }{
		{speed.Walk, ""}, {speed.Fly, "volo"}, {speed.Swim, "nuoto"},
		{speed.Climb, "scalata"}, {speed.Burrow, "scavo"},
	} {
		if movement.value == "" {
			continue
		}
		if movement.label == "" {
			parts = append(parts, movement.value)
		} else {
			parts = append(parts, movement.label+" "+movement.value)
		}
	}
	return strings.Join(parts, ", ")
}
