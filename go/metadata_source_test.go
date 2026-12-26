package pluginsdk

import (
	"context"
	"testing"

	"github.com/hyuan280/Sonicore-PluginSDK/go/gen"
)

type trackOnlySource struct {
	MetadataSource
	info *gen.MetadataSourceInfo
}

func (s trackOnlySource) Describe() *gen.MetadataSourceInfo { return s.info }

type artistLookupSource struct{ trackOnlySource }

type trackLookupSource struct{ trackOnlySource }

func (trackLookupSource) Lookup(_ context.Context, id string) (*gen.MetadataSourceCandidate, error) {
	return &gen.MetadataSourceCandidate{ExternalId: id}, nil
}

func (artistLookupSource) LookupArtist(_ context.Context, id string) (*gen.MetadataArtistDetail, error) {
	return &gen.MetadataArtistDetail{ExternalId: id}, nil
}

func TestMetadataSourceOptionalDiscovery(t *testing.T) {
	metadataSource.RLock()
	previous := metadataSource.impl
	metadataSource.RUnlock()
	t.Cleanup(func() { ProvideMetadataSource(previous) })
	ctx := t.Context()
	server := &metadataSourceServer{}
	base := trackOnlySource{info: &gen.MetadataSourceInfo{Fields: []gen.MetadataSourceField{
		gen.MetadataSourceField_METADATA_SOURCE_FIELD_TITLE, gen.MetadataSourceField_METADATA_SOURCE_FIELD_ARTIST_IMAGE,
	}}}
	ProvideMetadataSource(base)
	info, err := server.Describe(ctx, &gen.DescribeMetadataSourceRequest{})
	if err != nil || len(info.GetOperations()) != 0 || len(info.GetFields()) != 1 {
		t.Fatalf("track-only description: %v, %v", info, err)
	}
	ProvideMetadataSource(artistLookupSource{base})
	info, err = server.Describe(ctx, &gen.DescribeMetadataSourceRequest{})
	if err != nil || len(info.GetOperations()) != 1 || info.Operations[0] != gen.MetadataOperation_METADATA_OPERATION_LOOKUP_ARTIST || len(info.Fields) != 2 {
		t.Fatalf("artist lookup description: %v, %v", info, err)
	}
	detail, err := server.LookupArtist(ctx, &gen.LookupMetadataSourceRequest{ExternalId: "artist"})
	if err != nil || detail.GetExternalId() != "artist" {
		t.Fatalf("artist lookup: %v, %v", detail, err)
	}
	base.info.Fields = append(base.info.Fields, gen.MetadataSourceField_METADATA_SOURCE_FIELD_TRACK_ID)
	ProvideMetadataSource(base)
	info, err = server.Describe(ctx, &gen.DescribeMetadataSourceRequest{})
	if err != nil || !info.GetReportsTrackLookup() || len(info.GetOperations()) != 0 {
		t.Fatalf("track ID without lookup: %v, %v", info, err)
	}
	request := &gen.LookupMetadataSourceRequest{ExternalId: "track"}
	match, err := server.Lookup(ctx, request)
	if err != nil || match.GetCandidate() != nil {
		t.Fatalf("unsupported lookup: %v, %v", match, err)
	}
	ProvideMetadataSource(trackLookupSource{base})
	info, err = server.Describe(ctx, &gen.DescribeMetadataSourceRequest{})
	if err != nil || len(info.GetOperations()) != 1 || info.Operations[0] != gen.MetadataOperation_METADATA_OPERATION_LOOKUP_TRACK {
		t.Fatalf("track lookup description: %v, %v", info, err)
	}
	match, err = server.Lookup(ctx, request)
	if err != nil || match.GetCandidate().GetExternalId() != "track" {
		t.Fatalf("track lookup: %v, %v", match, err)
	}
}
