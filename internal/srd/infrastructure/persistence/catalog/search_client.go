package catalog

import (
	"context"
	"crypto/tls"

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

func (c *SearchClient) Close() error {
	return c.connection.Close()
}
