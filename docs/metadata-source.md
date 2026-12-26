# Building a metadata source plugin in Go

A metadata source returns ranked track candidates. Sonicore uses them to
identify local files, fill missing metadata and find covers. The plugin
implements `Describe` and `SearchCandidates`; the host handles `Identify`.
See the [Go interfaces](../go/metadata_source.go) and [gRPC contract](../proto/metadata_source.proto).

## 1. Create a plugin

Use Go 1.25 or later. In a new directory, initialize a module and download
the published Go SDK:

```sh
go mod init example.com/demo_catalog
go get github.com/hyuan280/Sonicore-PluginSDK/go@latest
```

Metadata sources require SDK v0.2.0 or later. Go records the resolved version
in `go.mod`, so subsequent builds use the selected version unless you upgrade it.

Create `manifest.toml`. The name must match the name passed to `Run` and the
executable filename. It also identifies the source in saved metadata. Choose
1–20 lowercase ASCII letters, digits, hyphens or underscores, starting with a
letter or digit. Avoid reserved names such as `user`, `musicbrainz`, `netease`,
`local` and `manual`.

```toml
[plugin]
name = "demo_catalog"
version = "0.1.0"
description = "Example track metadata source"
services = ["metadata_source"]
abi = "sonicore.plugin.v1"
```

## 2. Implement the required methods

Save this as `main.go`. The example has one fictional track and no external
IDs. Replace the in-memory search with your catalog's search when integrating
a real provider.

```go
package main

import (
	"context"
	"strings"

	pluginsdk "github.com/hyuan280/Sonicore-PluginSDK/go"
	"github.com/hyuan280/Sonicore-PluginSDK/go/gen"
)

type catalog struct{}

var _ pluginsdk.MetadataSource = catalog{}

func main() {
	pluginsdk.Run("demo_catalog", catalog{})
}

func (c catalog) Init(context.Context) error {
	pluginsdk.ProvideMetadataSource(c)
	return nil
}

func (catalog) Describe() *gen.MetadataSourceInfo {
	return &gen.MetadataSourceInfo{
		Label: "Demo Catalog",
		Fields: []gen.MetadataSourceField{
			gen.MetadataSourceField_METADATA_SOURCE_FIELD_TITLE,
			gen.MetadataSourceField_METADATA_SOURCE_FIELD_ARTISTS,
			gen.MetadataSourceField_METADATA_SOURCE_FIELD_ALBUM,
		},
	}
}

func (catalog) SearchCandidates(ctx context.Context, q *gen.MetadataSourceQuery) ([]*gen.MetadataSourceCandidate, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !strings.EqualFold(strings.TrimSpace(q.GetTitle()), "Paper Harbor") {
		return nil, nil
	}
	return []*gen.MetadataSourceCandidate{{
		Title: "Paper Harbor",
		Artists: []*gen.MetadataSourceArtist{{Name: "Example Ensemble"}},
		Album: "Field Notes",
		Score: 1,
	}}, nil
}
```

`Describe` requires a nonblank label and at least one supported field. The
query contains `Title`, `Artist`, `Album` and `TitleFromFilename`. It carries
no file path, hash, user ID or other source's IDs. Handle concurrent calls and
pass `ctx` to upstream requests. Return `nil, nil` for a miss and a non-nil
error for a failed search. Return candidates best first, with scores in `[0, 1]`.

## 3. How Sonicore chooses a match

For automatic identification, the host requires a title and artist. It compares
the title case-insensitively and compares normalized artist names in credit
order. If a file supplies an album, the final match must include that album.
Distinct matching track IDs or multiple matches without IDs are ambiguous.
Search scores help rank suggestions; they cannot override these checks.

Return all plausible candidates, including different versions. A title-only
search can still help with cover discovery. If you support track lookup, the
host checks the unique candidate's details before accepting it. Otherwise,
include the identifying tags directly in the search result.

## 4. Add optional capabilities

The SDK detects optional methods automatically. Declare the fields you can
provide in `Describe`; there is no need to populate `Operations` yourself.

| Go interface | Method | Purpose |
| --- | --- | --- |
| `MetadataTrackLookup` | `Lookup` | Track details by external ID |
| `MetadataArtistSearcher` | `SearchArtists` | Artist candidates by name |
| `MetadataReleaseSearcher` | `SearchReleases` | Album candidates by title |
| `MetadataArtistLookup` | `LookupArtist` | Artist details by external ID |
| `MetadataAlbumLookup` | `LookupAlbum` | Album details by external ID |

For example, to add track lookup to the sample, include
`gen.MetadataSourceField_METADATA_SOURCE_FIELD_TRACK_ID` in `Fields` and
`ExternalId: "track-1"` in the search result. Then add this method:

```go
var _ pluginsdk.MetadataTrackLookup = catalog{}

func (catalog) Lookup(ctx context.Context, id string) (*gen.MetadataSourceCandidate, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if id != "track-1" {
		return nil, nil
	}
	return &gen.MetadataSourceCandidate{
		ExternalId: id,
		Title: "Paper Harbor",
		Artists: []*gen.MetadataSourceArtist{{Name: "Example Ensemble"}},
		Album: "Field Notes",
		Year: 2024,
	}, nil
}
```

Declare `METADATA_SOURCE_FIELD_YEAR` as well if returning the year. You may
return track IDs without implementing lookup. For any detail lookup, return
`nil, nil` for an unknown ID and echo the requested ID on success.

- **IDs:** Preserve the original value. Use at most 36 characters, with no
  leading or trailing whitespace or NUL. A declared track ID is required on
  every hit. Invalid track IDs invalidate the hit; invalid optional artist
  and album IDs are dropped while retaining the names.
- **Text:** Titles and names are limited to 255 characters, genre to 128.
  Use two- or three-letter ASCII country codes, such as `JP`.
- **Lyrics:** Declare `METADATA_SOURCE_FIELD_LYRICS` and return text in
  `MetadataSourceCandidate.Lyrics` (up to 256 KiB). The host respects existing
  file lyrics.
- **Images:** Use `CoverArtUrl` for a track cover. For artist avatars declare
  `METADATA_SOURCE_FIELD_ARTIST_IMAGE` and return `CoverUrl` in artist search
  or lookup results.

## 5. Build and verify

```sh
go mod tidy
go build -o demo_catalog .
```

Place `manifest.toml` and `demo_catalog` in `<data_dir>/plugins/demo_catalog/`
on the Sonicore server. Discover, install and enable the plugin in plugin
management. Check that **Demo Catalog** appears in `/api/metadata/sources`.
Scan a file tagged with the sample title, artist and album. To isolate the
example, disable other network sources during the test. Try a different
artist to verify that the host declines the match. With lookup enabled, you
can also query `track-1` from the metadata editor.
