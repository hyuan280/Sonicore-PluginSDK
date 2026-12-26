package pluginsdk

import (
	"context"
	"slices"
	"sync"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	"github.com/hyuan280/Sonicore-PluginSDK/go/gen"
)

const MetadataSourceService = "metadata_source"

// MetadataSource provides track metadata. Methods must be safe for concurrent
// use. SearchCandidates returns best-first results. The host determines
// whether a candidate is a confident match.
type MetadataSource interface {
	Describe() *gen.MetadataSourceInfo
	SearchCandidates(context.Context, *gen.MetadataSourceQuery) ([]*gen.MetadataSourceCandidate, error)
}

// MetadataTrackLookup is optional. Return nil for an unknown track ID.
type MetadataTrackLookup interface {
	Lookup(context.Context, string) (*gen.MetadataSourceCandidate, error)
}

// Each optional interface is advertised automatically. Like MetadataSource,
// these methods must allow concurrent calls and return nil for a miss.
type MetadataArtistSearcher interface {
	SearchArtists(context.Context, string) ([]*gen.MetadataArtistDetail, error)
}

type MetadataReleaseSearcher interface {
	SearchReleases(context.Context, string) ([]*gen.MetadataRelease, error)
}

type MetadataArtistLookup interface {
	LookupArtist(context.Context, string) (*gen.MetadataArtistDetail, error)
}

type MetadataAlbumLookup interface {
	LookupAlbum(context.Context, string) (*gen.MetadataAlbumDetail, error)
}

var metadataSource struct {
	sync.RWMutex
	impl MetadataSource
}

// ProvideMetadataSource registers the source during plugin Init. The host
// reads its description after Init succeeds and before routing any queries.
func ProvideMetadataSource(source MetadataSource) {
	metadataSource.Lock()
	defer metadataSource.Unlock()
	metadataSource.impl = source
}

type metadataSourceServer struct {
	gen.UnimplementedMetadataSourceServiceServer
}

func dispatchMetadataSource[T any](call func(MetadataSource) (*T, error)) (response *T, err error) {
	metadataSource.RLock()
	source := metadataSource.impl
	metadataSource.RUnlock()
	if source == nil {
		return nil, status.Error(codes.Unimplemented, "metadata source not provided by plugin")
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			response = nil
			err = status.Error(codes.Internal, reportPanic(recovered).Error())
		}
	}()
	return call(source)
}

func (*metadataSourceServer) Describe(context.Context, *gen.DescribeMetadataSourceRequest) (*gen.MetadataSourceInfo, error) {
	return dispatchMetadataSource(func(source MetadataSource) (*gen.MetadataSourceInfo, error) {
		info := source.Describe()
		if info == nil {
			return nil, status.Error(codes.FailedPrecondition, "missing metadata source description")
		}
		// Describe may return a shared value. Derive operations from the
		// implementation rather than requiring a second declaration.
		info = proto.CloneOf(info)
		info.Operations = nil
		info.ReportsTrackLookup = true
		if _, ok := source.(MetadataTrackLookup); ok && slices.Contains(info.Fields, gen.MetadataSourceField_METADATA_SOURCE_FIELD_TRACK_ID) {
			info.Operations = append(info.Operations, gen.MetadataOperation_METADATA_OPERATION_LOOKUP_TRACK)
		}
		if _, ok := source.(MetadataArtistSearcher); ok {
			info.Operations = append(info.Operations, gen.MetadataOperation_METADATA_OPERATION_SEARCH_ARTISTS)
		}
		if _, ok := source.(MetadataReleaseSearcher); ok {
			info.Operations = append(info.Operations, gen.MetadataOperation_METADATA_OPERATION_SEARCH_RELEASES)
		}
		if _, ok := source.(MetadataArtistLookup); ok {
			info.Operations = append(info.Operations, gen.MetadataOperation_METADATA_OPERATION_LOOKUP_ARTIST)
		}
		if _, ok := source.(MetadataAlbumLookup); ok {
			info.Operations = append(info.Operations, gen.MetadataOperation_METADATA_OPERATION_LOOKUP_ALBUM)
		}
		if !slices.Contains(info.Operations, gen.MetadataOperation_METADATA_OPERATION_SEARCH_ARTISTS) && !slices.Contains(info.Operations, gen.MetadataOperation_METADATA_OPERATION_LOOKUP_ARTIST) {
			info.Fields = slices.DeleteFunc(info.Fields, func(field gen.MetadataSourceField) bool {
				return field == gen.MetadataSourceField_METADATA_SOURCE_FIELD_ARTIST_IMAGE
			})
		}
		return info, nil
	})
}

func (*metadataSourceServer) SearchCandidates(ctx context.Context, query *gen.MetadataSourceQuery) (*gen.MetadataSourceCandidates, error) {
	return dispatchMetadataSource(func(source MetadataSource) (*gen.MetadataSourceCandidates, error) {
		candidates, err := source.SearchCandidates(ctx, query)
		return &gen.MetadataSourceCandidates{Candidates: candidates}, err
	})
}

func (*metadataSourceServer) Lookup(ctx context.Context, request *gen.LookupMetadataSourceRequest) (*gen.MetadataSourceMatch, error) {
	return dispatchMetadataSource(func(source MetadataSource) (*gen.MetadataSourceMatch, error) {
		lookup, ok := source.(MetadataTrackLookup)
		if !ok || request.GetExternalId() == "" {
			return &gen.MetadataSourceMatch{}, nil
		}
		candidate, err := lookup.Lookup(ctx, request.GetExternalId())
		return &gen.MetadataSourceMatch{Candidate: candidate}, err
	})
}

func (*metadataSourceServer) SearchArtists(ctx context.Context, query *gen.MetadataNameQuery) (*gen.MetadataArtistResults, error) {
	return dispatchMetadataSource(func(source MetadataSource) (*gen.MetadataArtistResults, error) {
		searcher, ok := source.(MetadataArtistSearcher)
		if !ok {
			return &gen.MetadataArtistResults{}, nil
		}
		artists, err := searcher.SearchArtists(ctx, query.GetName())
		return &gen.MetadataArtistResults{Artists: artists}, err
	})
}

func (*metadataSourceServer) SearchReleases(ctx context.Context, query *gen.MetadataNameQuery) (*gen.MetadataReleaseResults, error) {
	return dispatchMetadataSource(func(source MetadataSource) (*gen.MetadataReleaseResults, error) {
		searcher, ok := source.(MetadataReleaseSearcher)
		if !ok {
			return &gen.MetadataReleaseResults{}, nil
		}
		releases, err := searcher.SearchReleases(ctx, query.GetName())
		return &gen.MetadataReleaseResults{Releases: releases}, err
	})
}

func (*metadataSourceServer) LookupArtist(ctx context.Context, request *gen.LookupMetadataSourceRequest) (*gen.MetadataArtistDetail, error) {
	return dispatchMetadataSource(func(source MetadataSource) (*gen.MetadataArtistDetail, error) {
		lookup, ok := source.(MetadataArtistLookup)
		if !ok {
			return &gen.MetadataArtistDetail{}, nil
		}
		detail, err := lookup.LookupArtist(ctx, request.GetExternalId())
		if detail == nil {
			detail = &gen.MetadataArtistDetail{}
		}
		return detail, err
	})
}

func (*metadataSourceServer) LookupAlbum(ctx context.Context, request *gen.LookupMetadataSourceRequest) (*gen.MetadataAlbumDetail, error) {
	return dispatchMetadataSource(func(source MetadataSource) (*gen.MetadataAlbumDetail, error) {
		lookup, ok := source.(MetadataAlbumLookup)
		if !ok {
			return &gen.MetadataAlbumDetail{}, nil
		}
		detail, err := lookup.LookupAlbum(ctx, request.GetExternalId())
		if detail == nil {
			detail = &gen.MetadataAlbumDetail{}
		}
		return detail, err
	})
}
