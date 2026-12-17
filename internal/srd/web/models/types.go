package models

type PageData struct {
	Title       string
	Description string
	Collection  string
	DocTitle    string
	DocID       string
	QueryString string
	TotalItems  int64
}

type Collection struct {
	Name        string `json:"name"`
	Label       string `json:"label"`
	Description string `json:"description"`
	Count       int64  `json:"count"`
}

type CollectionGroup struct {
	Slug        string
	Label       string
	Description string
	Collections []Collection
	Total       int64
}

type HomePageData struct {
	PageData
	Collections []Collection
	Groups      []CollectionGroup
	Total       int64
	Editions    int
}

type AreaPageData struct {
	PageData
	Group CollectionGroup
}

type Document struct {
	ID              string                 `json:"_id"`
	Title           string                 `json:"title"`
	Collection      string                 `json:"collection,omitempty"`
	CollectionLabel string                 `json:"collection_label,omitempty"`
	Snippet         string                 `json:"snippet,omitempty"`
	DisplayElements []DocumentDisplayField `json:"display_elements"`
	Translated      bool                   `json:"translated"`
}

type DocumentDisplayField struct {
	Value string `json:"value"`
	Type  string `json:"type,omitempty"`
}

type FilterValueOption struct {
	Value string
	Count int64
}

type FilterOption struct {
	Name          string
	Label         string
	Values        []FilterValueOption
	CurrentValue  string
	CurrentValues []string
}

type QuickFilterChip struct {
	Label  string
	Values []string
	Active bool
}

type QuickFilterData struct {
	FilterName string
	Chips      []QuickFilterChip
}

type CollectionPageData struct {
	PageData
	Documents   []Document
	Filters     []FilterOption
	QuickFilter *QuickFilterData
	Query       string
	Page        int
	PageSize    int
	Total       int64
	TotalPages  int
	HasNext     bool
	HasPrev     bool
	StartItem   int
	EndItem     int
}

type ItemPageData struct {
	PageData
	BodyRaw         string
	BodyHTML        string // used for collections without stat-block templates
	PrevID          string
	NextID          string
	Position        int
	Total           int
	CollectionLabel string
	SourceShort     string // edition badge (e.g. "5e", "5.5e"); empty if single source

	// Version switcher — populated when the same slug exists in multiple sources.
	Versions []VersionTab

	// Stat-block view models — at most one is set based on collection type.
	// The template checks these before falling back to BodyHTML.
	Spell   *SpellStatBlock
	Monster *MonsterStatBlock
	Class   *ClassStatBlock
	Species *SpeciesStatBlock
}

// VersionTab represents one edition tab in the version switcher.
type VersionTab struct {
	SourceShort string // e.g. "5.5e"
	URL         string // e.g. "/srd/incantesimi/5.5e/palla-di-fuoco"
	IsCurrent   bool
	Label       string // display label, e.g. "5.5e"
}

type ErrorPageData struct {
	PageData
	ErrorTitle   string
	ErrorMessage string
	ErrorCode    int
}

type CollectionSearchResult struct {
	CollectionName  string
	CollectionLabel string
	Documents       []Document
	Total           int64
	HasMore         bool
}

type SearchPageData struct {
	PageData
	Query       string
	Results     []CollectionSearchResult
	Total       int64
	Collections []Collection
}

// SearchBrowseData holds the data for the two-panel search browse dropdown.
type SearchBrowseData struct {
	Collections      []Collection
	ActiveCollection string
	Documents        []Document
	CollectionName   string
	CollectionLabel  string
	Query            string
}

type CatalogDetailData struct {
	PageData
	ResourceType          string
	ResourceLabel         string
	Edition               string
	Slug                  string
	Name                  string
	Description           string
	DescriptionHTML       string
	SpellResolution       *CatalogSpellResolution
	SpellArea             string
	SpellCasting          []CatalogDetailField
	MonsterCombat         *CatalogMonsterCombat
	MonsterTurn           *CatalogMonsterTurn
	ClassProgression      *CatalogClassProgression
	ClassHitDie           string
	SubclassProgression   *CatalogSubclassProgression
	ItemSummary           *CatalogItemSummary
	AncestrySummary       []CatalogDetailField
	DescriptionParagraphs []string
	Fields                []CatalogDetailField
	Complete              bool
	Markdown              string
	JSON                  string
	PassageParagraph      int
	PassageStart          int
	PassageEnd            int
	PassageSelected       bool
}

type CatalogSpellResolution struct {
	Ability        string
	Failure        string
	Success        string
	SuccessDetails string
	DamageByLevel  []CatalogSpellDamageLevel
}

type CatalogSpellDamageLevel struct {
	Level  string
	Damage string
}

type CatalogMonsterCombat struct {
	ArmorClass      string
	ArmorClassHTML  string
	HitPoints       string
	Speed           string
	ChallengeRating string
}

type CatalogMonsterTurn struct {
	Actions      []CatalogMonsterTurnAction
	BonusActions []CatalogMonsterTurnAction
	Reactions    []CatalogMonsterTurnAction
	Skills       []string
}

type CatalogMonsterTurnAction struct {
	Name            string
	DescriptionHTML string
	Fields          []CatalogDetailField
}

type CatalogClassProgression struct {
	Rows     []CatalogClassProgressionRow
	Features []CatalogClassFeature
}

type CatalogClassProgressionRow struct {
	Level      int
	Features   []CatalogClassFeature
	Subclasses []CatalogClassSubclassGrant
	Choices    []string
}

type CatalogClassSubclassGrant struct {
	Href    string
	Name    string
	Feature CatalogClassFeature
}

type CatalogClassFeature struct {
	Slug            string
	Name            string
	DescriptionHTML string
}

type CatalogSubclassProgression struct {
	ParentName string
	ParentHref string
	Rows       []CatalogClassProgressionRow
	Features   []CatalogSubclassFeature
}

type CatalogSubclassFeature struct {
	Slug            string
	Name            string
	DescriptionHTML string
}

type CatalogItemSummary struct {
	DescriptionHTML string
	Cost            string
}

type CatalogDetailField struct {
	Href            string
	Label           string
	Value           string
	PassageStart    int
	PassageEnd      int
	PassageSelected bool
	Fields          []CatalogDetailField
	Items           []CatalogDetailField
}
