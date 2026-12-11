package catalog

import (
	"context"

	searchv1 "github.com/prodzombie/quintaedizione.api/api/proto/search/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
)

type SearchResult struct {
	ResourceType string
	Slug         string
	ClassSlug    string
	Name         string
	Before       string
	Match        string
	After        string
}

type SearchClient struct {
	connection *grpc.ClientConn
	service    searchv1.SearchServiceClient
}

func NewSearchClient(ctx context.Context, address string) (*SearchClient, error) {
	connection, err := grpc.NewClient(address, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, err
	}
	return &SearchClient{connection: connection, service: searchv1.NewSearchServiceClient(connection)}, nil
}

func (c *SearchClient) Search(ctx context.Context, query string) ([]SearchResult, error) {
	ctx = metadata.AppendToOutgoingContext(ctx, "accept-language", "it")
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
