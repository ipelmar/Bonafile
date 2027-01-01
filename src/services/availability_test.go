package services

import (
	"context"
	"errors"
	"testing"

	"github.com/ipelmar/bonafile/src/storage"
)

type availabilityFixture struct{}

func (availabilityFixture) Identity(context.Context) (storage.Identity, error) {
	return storage.Identity{ID: "local"}, nil
}

func (availabilityFixture) IsPinned(_ context.Context, cid string) (bool, error) {
	return cid == "pinned", nil
}

func (availabilityFixture) HasLocalRoot(_ context.Context, cid string) (bool, error) {
	return cid != "missing", nil
}

func (availabilityFixture) FindProviders(_ context.Context, cid string, _ int) (map[string]struct{}, error) {
	if cid == "missing" {
		return nil, errors.New("lookup failed")
	}
	return map[string]struct{}{"local": {}, "peer": {}}, context.DeadlineExceeded
}

func TestInspectAvailabilitySeparatesPinsAndProviderObservations(t *testing.T) {
	cids := []string{"missing", "cached", "pinned"}
	result, err := InspectAvailability(t.Context(), availabilityFixture{}, cids, true)
	if err != nil {
		t.Fatal(err)
	}
	missing, cached, pinned := result.Objects[0], result.Objects[1], result.Objects[2]
	if *missing.LocalRoot || *missing.Pinned || missing.Providers != nil || !missing.Partial {
		t.Fatalf("missing object or failed lookup misreported: %+v", missing)
	}
	if !*cached.LocalRoot || *cached.Pinned {
		t.Fatalf("cached object misreported: %+v", cached)
	}
	if !*pinned.Pinned || !*pinned.LocalRoot || !pinned.Partial || !pinned.SelfProvider || pinned.Providers == nil || *pinned.Providers != 1 {
		t.Fatalf("routing lookup misreported: %+v", pinned)
	}
}

type singleProviderFixture struct {
	availabilityFixture
}

func (singleProviderFixture) FindProviders(context.Context, string, int) (map[string]struct{}, error) {
	return map[string]struct{}{"local": {}}, nil
}

func TestInspectAvailabilityDoesNotCountLocalNodeAsRemote(t *testing.T) {
	// Several commit objects served by one node are still one provider per
	// object; neither the local pin nor another commit adds a remote peer.
	result, err := InspectAvailability(t.Context(), singleProviderFixture{}, []string{"pinned", "cached"}, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, object := range result.Objects {
		if !object.SelfProvider || object.Providers == nil || *object.Providers != 0 || object.Partial {
			t.Fatalf("single local provider misreported: %+v", object)
		}
	}
}
