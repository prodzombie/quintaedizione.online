package catalog

import (
	"context"
	"crypto/tls"
	"fmt"

	monstersv1 "github.com/prodzombie/quintaedizione.api/api/proto/monsters/v1"
	searchv1 "github.com/prodzombie/quintaedizione.api/api/proto/search/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
)

type SearchResult struct {
	ResourceType string `json:"resource_type"`
	Slug         string `json:"slug"`
	ClassSlug    string `json:"class_slug,omitempty"`
	Name         string `json:"name"`
	Before       string `json:"excerpt_before"`
	Match        string `json:"excerpt_match"`
	After        string `json:"excerpt_after"`
}

type MonsterSummary struct {
	Slug string
	Name string
}

type SearchDocument struct {
	ResourceType           string
	Slug                   string
	ClassSlug              string
	Name                   string
	EnglishName            string
	SpellLevel             *int32
	SpellRange             string
	SpellCastingTime       string
	MonsterArmorClass      *int32
	MonsterHitPoints       *int32
	MonsterChallengeRating *float64
	QuickFacts             []SearchQuickFact
	Sections               []SearchSection
}

type SearchQuickFact struct {
	Label string
	Value string
}

type SearchSection struct {
	ID      string
	Heading string
	Text    string
}

type SearchClient struct {
	connection *grpc.ClientConn
	service    searchv1.SearchServiceClient
	apiKey     string
}

type SearchClientOptions struct {
	APIKey string
	TLS    bool
}

func NewSearchClient(ctx context.Context, address string, options SearchClientOptions) (*SearchClient, error) {
	transportCredentials := credentials.TransportCredentials(insecure.NewCredentials())
	if options.TLS {
		transportCredentials = credentials.NewTLS(&tls.Config{MinVersion: tls.VersionTLS12})
	}
	connection, err := grpc.NewClient(address, grpc.WithTransportCredentials(transportCredentials))
	if err != nil {
		return nil, err
	}
	return &SearchClient{connection: connection, service: searchv1.NewSearchServiceClient(connection), apiKey: options.APIKey}, nil
}

func (c *SearchClient) Search(ctx context.Context, query string) ([]SearchResult, error) {
	ctx = metadata.AppendToOutgoingContext(ctx, "accept-language", "it")
	if c.apiKey != "" {
		ctx = metadata.AppendToOutgoingContext(ctx, "x-api-key", c.apiKey)
	}
	response, err := c.service.Search(ctx, &searchv1.SearchRequest{Query: query})
	if err != nil {
		return nil, err
	}
	results := make([]SearchResult, 0, len(response.GetItems()))
	for _, item := range response.GetItems() {
		results = append(results, SearchResult{
			ResourceType: item.GetResourceType(),
			Slug:         item.GetSlug(),
			ClassSlug:    item.GetClassSlug(),
			Name:         item.GetName(),
			Before:       item.GetExcerptBefore(),
			Match:        item.GetExcerptMatch(),
			After:        item.GetExcerptAfter(),
		})
	}
	return results, nil
}

func (c *SearchClient) ListMonsters(ctx context.Context) ([]MonsterSummary, error) {
	client := monstersv1.NewMonstersServiceClient(c.connection)
	ctx = metadataForCatalog(ctx, c.apiKey)
	var summaries []MonsterSummary
	pageToken := ""
	for {
		response, err := client.ListMonsters(ctx, &monstersv1.ListMonstersRequest{PageSize: 100, PageToken: pageToken})
		if err != nil {
			return nil, err
		}
		for _, item := range response.GetItems() {
			summaries = append(summaries, MonsterSummary{Slug: item.GetSlug(), Name: item.GetName()})
		}
		pageToken = response.GetNextPageToken()
		if pageToken == "" {
			return summaries, nil
		}
	}
}

func (c *SearchClient) ListSearchDocuments(ctx context.Context) ([]SearchDocument, string, error) {
	ctx = metadataForCatalog(ctx, c.apiKey)
	var documents []SearchDocument
	pageToken := ""
	revision := ""
	firstPage := true
	seenTokens := map[string]struct{}{}
	for {
		response, err := c.service.ListSearchDocuments(ctx, &searchv1.ListSearchDocumentsRequest{PageSize: 100, PageToken: pageToken})
		if err != nil {
			return nil, "", err
		}
		if firstPage {
			revision = response.GetRevision()
			firstPage = false
			if revision == "" {
				return nil, "", fmt.Errorf("catalog search document response has no revision")
			}
		} else if response.GetRevision() != revision {
			return nil, "", fmt.Errorf("catalog revision changed while reading search documents")
		}
		for _, item := range response.GetItems() {
			facts := make([]SearchQuickFact, 0, len(item.GetQuickFacts()))
			for _, fact := range item.GetQuickFacts() {
				facts = append(facts, SearchQuickFact{Label: fact.GetLabel(), Value: fact.GetValue()})
			}
			sections := make([]SearchSection, 0, len(item.GetSections()))
			for _, section := range item.GetSections() {
				sections = append(sections, SearchSection{ID: section.GetSectionId(), Heading: section.GetHeading(), Text: section.GetText()})
			}
			documents = append(documents, SearchDocument{
				ResourceType:           item.GetResourceType(),
				Slug:                   item.GetSlug(),
				ClassSlug:              item.GetClassSlug(),
				Name:                   item.GetName(),
				EnglishName:            item.GetEnglishName(),
				SpellLevel:             item.SpellLevel,
				SpellRange:             item.GetSpellRange(),
				SpellCastingTime:       item.GetSpellCastingTime(),
				MonsterArmorClass:      item.MonsterArmorClass,
				MonsterHitPoints:       item.MonsterHitPoints,
				MonsterChallengeRating: item.MonsterChallengeRating,
				QuickFacts:             facts,
				Sections:               sections,
			})
		}
		pageToken = response.GetNextPageToken()
		if pageToken == "" {
			return documents, revision, nil
		}
		if _, exists := seenTokens[pageToken]; exists {
			return nil, "", fmt.Errorf("catalog search document pagination repeated a continuation token")
		}
		seenTokens[pageToken] = struct{}{}
	}
}

func (c *SearchClient) Close() error {
	return c.connection.Close()
}
