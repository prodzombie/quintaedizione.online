package models

type PageData struct {
	Title       string
	Description string
}

type CatalogDetailData struct {
	PageData
	ResourceType          string
	ResourceLabel         string
	Edition               string
	Slug                  string
	Name                  string
	Subtitle              string
	Description           string
	DescriptionHTML       string
	SpellResolution       *CatalogSpellResolution
	SpellArea             string
	SpellBasics           []CatalogDetailField
	SpellQuick            []CatalogDetailField
	SpellCasting          []CatalogDetailField
	SpellHigher           []CatalogDetailField
	SpellTables           []CatalogSpellTable
	Monster               *CatalogMonster
	ClassProgression      *CatalogClassProgression
	SubclassProgression   *CatalogSubclassProgression
	Facts                 []CatalogDetailField
	Panels                []CatalogPanel
	DescriptionParagraphs []string
	Fields                []CatalogDetailField
	Complete              bool
	Markdown              string
	JSON                  string
}

// A panel is a readable part of the server-rendered article, even without JS.
type CatalogPanel struct {
	ID, Label, Heading string
	DescriptionHTML    string
	Facts              []CatalogDetailField
	Fields             []CatalogDetailField
	Entries            []CatalogPanelEntry
}

type CatalogPanelEntry struct {
	Name, DescriptionHTML string
	Fields                []CatalogDetailField
}

func (d *CatalogDetailData) AddPanel(panel CatalogPanel) {
	if panel.DescriptionHTML != "" || len(panel.Facts) != 0 || len(panel.Fields) != 0 || len(panel.Entries) != 0 {
		d.Panels = append(d.Panels, panel)
	}
}

type CatalogSpellResolution struct {
	Ability        string
	Failure        string
	Success        string
	SuccessDetails string
	DamageByLevel  []CatalogSpellLevel
}

type CatalogSpellTable struct {
	Title, Label string
	Rows         []CatalogSpellLevel
}

type CatalogSpellLevel struct {
	Level, Value string
}

type CatalogMonster struct {
	Identity     string
	Stats        []CatalogDetailField
	Notes        []CatalogDetailField
	Scores       []CatalogAbility
	Saves        []string
	Traits       []CatalogMonsterTurnAction
	Legendary    []CatalogMonsterTurnAction
	Actions      []CatalogMonsterTurnAction
	BonusActions []CatalogMonsterTurnAction
	Reactions    []CatalogMonsterTurnAction
	Skills       []string
}

type CatalogAbility struct {
	Name     string
	Score    int
	Modifier string
}

type CatalogMonsterTurnAction struct {
	Name            string
	Usage           string
	DescriptionHTML string
	SpellGroups     []CatalogMonsterSpellGroup
	Rolls           []CatalogDetailField
	Fields          []CatalogDetailField
}

type CatalogMonsterSpellGroup struct {
	Label           string
	DescriptionHTML string
	Spells          []CatalogMonsterSpell
}

type CatalogMonsterSpell struct {
	Name string
	Href string
	Note string
}

type CatalogClassProgression struct {
	HasSubclassGrants bool
	HasChoices        bool
	Facts             []CatalogDetailField
	Starting          []CatalogDetailField
	Multiclass        []CatalogDetailField
	Casting           []CatalogDetailField
	Topics            []CatalogTopic
	SlotHeaders       []string
	Rows              []CatalogClassProgressionRow
	Features          []CatalogClassFeature
}

type CatalogTopic struct {
	Name, DescriptionHTML string
}

type CatalogClassProgressionRow struct {
	ProficiencyBonus string
	Slots            []string
	Level            int
	Features         []CatalogClassFeature
	Subclasses       []CatalogClassSubclassGrant
	Choices          []string
}

type CatalogClassSubclassGrant struct {
	Href    string
	Name    string
	Feature CatalogClassFeature
}

type CatalogClassFeature struct {
	Level           int
	Slug            string
	Name            string
	DescriptionHTML string
}

type CatalogSubclassProgression struct {
	ParentName string
	ParentHref string
	Rows       []CatalogClassProgressionRow
	Features   []CatalogClassFeature
}

type CatalogDetailField struct {
	Alternatives bool
	Href         string
	Prefix       string
	Label        string
	Value        string
	Fields       []CatalogDetailField
	Items        []CatalogDetailField
}
