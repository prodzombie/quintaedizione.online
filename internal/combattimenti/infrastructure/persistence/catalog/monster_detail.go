package catalog

import (
	"errors"
	"fmt"
	"sort"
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

func monsterFromDetail(source, slug string, detail catalogapi.Detail) (monster.Monster, error) {
	if !detail.Complete {
		return monster.Monster{}, errors.New("monster: complete API detail required")
	}
	fields := detail.Fields
	name := detail.Name
	if name == "" {
		name, _ = fields["name"].(string)
	}
	typeName, _ := fields["type"].(string)
	if label, ok := creatureTypeLabels[strings.ToLower(typeName)]; ok {
		typeName = label
	}
	return monster.Monster{
		ID:     slug,
		Source: source,
		Name:   name,
		Type:   typeName,
		Size:   fieldString(fields["size"]),
		CR:     formatChallengeRating(fields["challenge_rating"]),
		XP:     fieldInt(fields["xp"]),
		HP:     formatHitPoints(fields),
		AC:     formatArmorClass(fields["armor_class"]),
		Speed:  formatSpeed(fields["speed"]),
	}, nil
}

func fieldString(value any) string {
	if value == nil {
		return ""
	}
	return fmt.Sprint(value)
}

func fieldInt(value any) int {
	switch value := value.(type) {
	case float64:
		return int(value)
	case int:
		return value
	case string:
		parsed, _ := strconv.Atoi(value)
		return parsed
	default:
		return 0
	}
}

func formatChallengeRating(value any) string {
	var rating float64
	switch value := value.(type) {
	case float64:
		rating = value
	case int:
		rating = float64(value)
	case string:
		rating, _ = strconv.ParseFloat(value, 64)
	default:
		return ""
	}
	fractions := map[float64]string{0.125: "1/8", 0.25: "1/4", 0.5: "1/2"}
	if fraction, ok := fractions[rating]; ok {
		return fraction
	}
	return strconv.FormatFloat(rating, 'f', -1, 64)
}

func formatHitPoints(fields map[string]any) string {
	hitPoints := fieldString(fields["hit_points"])
	roll := fieldString(fields["hit_points_roll"])
	if hitPoints == "" {
		return ""
	}
	if roll != "" {
		return hitPoints + " (" + roll + ")"
	}
	return hitPoints
}

func formatArmorClass(value any) string {
	entries, ok := value.([]any)
	if !ok {
		return fieldString(value)
	}
	formatted := make([]string, 0, len(entries))
	for _, entry := range entries {
		fields, ok := entry.(map[string]any)
		if !ok {
			formatted = append(formatted, fieldString(entry))
			continue
		}
		value := fieldString(fields["value"])
		if value == "" {
			continue
		}
		kind, _ := fields["type"].(string)
		if kind == "natural" {
			value += " (armatura naturale)"
		}
		formatted = append(formatted, value)
	}
	return strings.Join(formatted, ", ")
}

func formatSpeed(value any) string {
	speeds, ok := value.(map[string]any)
	if !ok {
		return fieldString(value)
	}
	labels := map[string]string{"walk": "", "fly": "volo", "swim": "nuoto", "climb": "scalata", "burrow": "scavo"}
	keys := make([]string, 0, len(speeds))
	for key := range speeds {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		order := func(key string) int {
			switch key {
			case "walk":
				return 0
			case "fly":
				return 1
			case "swim":
				return 2
			case "climb":
				return 3
			case "burrow":
				return 4
			default:
				return 5
			}
		}
		if order(keys[i]) == order(keys[j]) {
			return keys[i] < keys[j]
		}
		return order(keys[i]) < order(keys[j])
	})
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		label, known := labels[key]
		if !known {
			label = key
		}
		movement := fieldString(speeds[key])
		if label == "" {
			parts = append(parts, movement)
		} else {
			parts = append(parts, label+" "+movement)
		}
	}
	return strings.Join(parts, ", ")
}
