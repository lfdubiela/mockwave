package mongodb_test

import (
	"encoding/json"
	"testing"

	"github.com/mockwave/mockwave/domain"
	"github.com/mockwave/mockwave/internal/adapters/out/mongodb"
	"github.com/mockwave/mockwave/internal/adapters/out/mongodb/mongotest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestMongo_GetRules_Empty(t *testing.T) {
	t.Run("empty", func(t *testing.T) {
		mt := mongotest.New(t)
		mt.AddMockResponses(mongotest.CreateCursorResponse(0, "mockwave.rules", mongotest.FirstBatch))
		s := mongodb.NewStoreFromClient(mt.Client, "mockwave")
		rules, err := s.GetRules()
		require.NoError(mt, err)
		assert.Empty(mt, rules)
	})
}

func TestMongo_GetRules_ReturnsAll(t *testing.T) {
	t.Run("two rules", func(t *testing.T) {
		mt := mongotest.New(t)
		r1 := domain.Rule{
			ID:      "r1",
			Match:   domain.MatchCriteria{Protocol: "http", Method: "GET", Path: "/ping"},
			Buckets: []domain.WeightedBucket{{Weight: 1, Action: domain.ActionSimulate, SimulationID: "s1"}},
		}
		mt.AddMockResponses(
			mongotest.CreateCursorResponse(1, "mockwave.rules", mongotest.FirstBatch,
				bson.D{{Key: "_id", Value: "r1"}, {Key: "data", Value: r1}},
			),
			mongotest.CreateCursorResponse(0, "mockwave.rules", mongotest.NextBatch),
		)
		s := mongodb.NewStoreFromClient(mt.Client, "mockwave")
		rules, err := s.GetRules()
		require.NoError(mt, err)
		require.Len(mt, rules, 1)
		assert.Equal(mt, "r1", rules[0].ID)
		assert.Equal(mt, "/ping", rules[0].Match.Path)
	})
}

func TestMongo_GetSimulation_Found(t *testing.T) {
	t.Run("found", func(t *testing.T) {
		mt := mongotest.New(t)
		sim := domain.Simulation{ID: "s1", Protocol: "http", Response: domain.HTTPResponse{Status: 200}}
		mt.AddMockResponses(
			mongotest.CreateCursorResponse(1, "mockwave.simulations", mongotest.FirstBatch,
				bson.D{{Key: "_id", Value: "s1"}, {Key: "data", Value: sim}},
			),
			mongotest.CreateCursorResponse(0, "mockwave.simulations", mongotest.NextBatch),
		)
		s := mongodb.NewStoreFromClient(mt.Client, "mockwave")
		got, err := s.GetSimulation("s1")
		require.NoError(mt, err)
		require.NotNil(mt, got)
		assert.Equal(mt, "s1", got.ID)
		assert.Equal(mt, 200, got.Response.Status)
	})
}

// An object body must serialize back to the JSON it was saved as. Driver v1
// decoded it to a type that marshaled as [{"Key":...,"Value":...}], so mocks
// stored in MongoDB or Cosmos served the wrong payload.
func TestMongo_GetSimulation_ObjectBodyKeepsJSONShape(t *testing.T) {
	t.Run("object body", func(t *testing.T) {
		mt := mongotest.New(t)
		const want = `{"user":{"id":7,"tags":["a",{"k":true}]},"next":null}`
		var body interface{}
		require.NoError(mt, json.Unmarshal([]byte(want), &body))
		sim := domain.Simulation{ID: "s1", Protocol: "http", Response: domain.HTTPResponse{Status: 200, Body: body}}
		mt.AddMockResponses(mongotest.CreateCursorResponse(0, "mockwave.simulations", mongotest.FirstBatch,
			bson.D{{Key: "_id", Value: "s1"}, {Key: "data", Value: sim}},
		))
		s := mongodb.NewStoreFromClient(mt.Client, "mockwave")
		got, err := s.GetSimulation("s1")
		require.NoError(mt, err)
		require.NotNil(mt, got)
		raw, err := json.Marshal(got.Response.Body)
		require.NoError(mt, err)
		assert.JSONEq(mt, want, string(raw))
	})
}

func TestMongo_GetSimulation_NotFound(t *testing.T) {
	t.Run("not found", func(t *testing.T) {
		mt := mongotest.New(t)
		mt.AddMockResponses(mongotest.CreateCursorResponse(0, "mockwave.simulations", mongotest.FirstBatch))
		s := mongodb.NewStoreFromClient(mt.Client, "mockwave")
		got, err := s.GetSimulation("missing")
		require.NoError(mt, err)
		assert.Nil(mt, got)
	})
}

func TestMongo_SaveRule(t *testing.T) {
	t.Run("upsert", func(t *testing.T) {
		mt := mongotest.New(t)
		mt.AddMockResponses(
			bson.D{{Key: "ok", Value: 1}, {Key: "n", Value: 0}, {Key: "nModified", Value: 0}},
			bson.D{{Key: "ok", Value: 1}, {Key: "n", Value: 1}, {Key: "nModified", Value: 1}}, // bumpVersion
		)
		s := mongodb.NewStoreFromClient(mt.Client, "mockwave")
		rule := domain.Rule{
			ID:      "r1",
			Match:   domain.MatchCriteria{Protocol: "http", Method: "GET", Path: "/x"},
			Buckets: []domain.WeightedBucket{{Weight: 1, Action: domain.ActionSimulate, SimulationID: "s1"}},
		}
		require.NoError(mt, s.SaveRule(rule))
	})
}

func TestMongo_SaveSimulation(t *testing.T) {
	t.Run("upsert", func(t *testing.T) {
		mt := mongotest.New(t)
		mt.AddMockResponses(
			bson.D{{Key: "ok", Value: 1}, {Key: "n", Value: 0}, {Key: "nModified", Value: 0}},
			bson.D{{Key: "ok", Value: 1}, {Key: "n", Value: 1}, {Key: "nModified", Value: 1}}, // bumpVersion
		)
		s := mongodb.NewStoreFromClient(mt.Client, "mockwave")
		require.NoError(mt, s.SaveSimulation(domain.Simulation{ID: "s1", Protocol: "http"}))
	})
}

func TestMongo_DeleteRule(t *testing.T) {
	t.Run("delete", func(t *testing.T) {
		mt := mongotest.New(t)
		mt.AddMockResponses(
			bson.D{{Key: "ok", Value: 1}, {Key: "n", Value: 1}},
			bson.D{{Key: "ok", Value: 1}, {Key: "n", Value: 1}, {Key: "nModified", Value: 1}}, // bumpVersion
		)
		s := mongodb.NewStoreFromClient(mt.Client, "mockwave")
		require.NoError(mt, s.DeleteRule("r1"))
	})
}

func TestMongo_ListSimulations(t *testing.T) {
	t.Run("all sims", func(t *testing.T) {
		mt := mongotest.New(t)
		sim := domain.Simulation{ID: "s1", Protocol: "http", Response: domain.HTTPResponse{Status: 200}}
		mt.AddMockResponses(
			mongotest.CreateCursorResponse(1, "mockwave.simulations", mongotest.FirstBatch,
				bson.D{{Key: "_id", Value: "s1"}, {Key: "data", Value: sim}},
			),
			mongotest.CreateCursorResponse(0, "mockwave.simulations", mongotest.NextBatch),
		)
		s := mongodb.NewStoreFromClient(mt.Client, "mockwave")
		sims, err := s.ListSimulations()
		require.NoError(mt, err)
		require.Len(mt, sims, 1)
		assert.Equal(mt, "s1", sims[0].ID)
	})
}

func TestMongo_DeleteSimulation(t *testing.T) {
	t.Run("delete", func(t *testing.T) {
		mt := mongotest.New(t)
		mt.AddMockResponses(
			bson.D{{Key: "ok", Value: 1}, {Key: "n", Value: 1}},
			bson.D{{Key: "ok", Value: 1}, {Key: "n", Value: 1}, {Key: "nModified", Value: 1}}, // bumpVersion
		)
		s := mongodb.NewStoreFromClient(mt.Client, "mockwave")
		require.NoError(mt, s.DeleteSimulation("s1"))
	})
}

func TestStore_SaveFaultProfile(t *testing.T) {
	t.Run("upsert + version bump", func(t *testing.T) {
		mt := mongotest.New(t)
		mt.AddMockResponses(
			bson.D{{Key: "ok", Value: 1}, {Key: "n", Value: 0}, {Key: "nModified", Value: 0}}, // UpdateOne (fault_profiles upsert)
			bson.D{{Key: "ok", Value: 1}, {Key: "n", Value: 1}, {Key: "nModified", Value: 1}}, // bumpVersion
		)
		s := mongodb.NewStoreFromClient(mt.Client, "mockwave")
		err := s.SaveFaultProfile(domain.FaultProfile{ID: "fp1", Name: "p", Enabled: true,
			Faults: []domain.Fault{{Type: domain.FaultError, Probability: 1, Params: domain.FaultParams{StatusCode: 503}}}})
		require.NoError(mt, err)
	})
}

func TestStore_GetFaultProfile_NotFound(t *testing.T) {
	t.Run("miss returns nil,nil", func(t *testing.T) {
		mt := mongotest.New(t)
		mt.AddMockResponses(mongotest.CreateCursorResponse(0, "mockwave.fault_profiles", mongotest.FirstBatch))
		s := mongodb.NewStoreFromClient(mt.Client, "mockwave")
		got, err := s.GetFaultProfile("nope")
		require.NoError(mt, err)
		assert.Nil(mt, got)
	})
}

func TestStore_GetFaultProfile_Hit(t *testing.T) {
	t.Run("hit decodes data", func(t *testing.T) {
		mt := mongotest.New(t)
		p := domain.FaultProfile{ID: "fp1", Name: "p", Enabled: true,
			Faults: []domain.Fault{{Type: domain.FaultError, Probability: 1, Params: domain.FaultParams{StatusCode: 503}}}}
		mt.AddMockResponses(
			mongotest.CreateCursorResponse(1, "mockwave.fault_profiles", mongotest.FirstBatch,
				bson.D{{Key: "_id", Value: "fp1"}, {Key: "data", Value: p}},
			),
			mongotest.CreateCursorResponse(0, "mockwave.fault_profiles", mongotest.NextBatch),
		)
		s := mongodb.NewStoreFromClient(mt.Client, "mockwave")
		got, err := s.GetFaultProfile("fp1")
		require.NoError(mt, err)
		require.NotNil(mt, got)
		assert.Equal(mt, "p", got.Name)
	})
}

func TestStore_ListFaultProfiles(t *testing.T) {
	t.Run("list", func(t *testing.T) {
		mt := mongotest.New(t)
		p := domain.FaultProfile{ID: "fp1", Name: "p", Enabled: true}
		mt.AddMockResponses(
			mongotest.CreateCursorResponse(1, "mockwave.fault_profiles", mongotest.FirstBatch,
				bson.D{{Key: "_id", Value: "fp1"}, {Key: "data", Value: p}},
			),
			mongotest.CreateCursorResponse(0, "mockwave.fault_profiles", mongotest.NextBatch),
		)
		s := mongodb.NewStoreFromClient(mt.Client, "mockwave")
		list, err := s.ListFaultProfiles()
		require.NoError(mt, err)
		require.Len(mt, list, 1)
		assert.Equal(mt, "fp1", list[0].ID)
	})
}

func TestStore_DeleteFaultProfile(t *testing.T) {
	t.Run("delete + version bump", func(t *testing.T) {
		mt := mongotest.New(t)
		mt.AddMockResponses(
			bson.D{{Key: "ok", Value: 1}, {Key: "n", Value: 1}},                               // DeleteOne
			bson.D{{Key: "ok", Value: 1}, {Key: "n", Value: 1}, {Key: "nModified", Value: 1}}, // bumpVersion
		)
		s := mongodb.NewStoreFromClient(mt.Client, "mockwave")
		require.NoError(mt, s.DeleteFaultProfile("fp1"))
	})
}

func TestStore_SaveScenario(t *testing.T) {
	t.Run("upsert + version bump", func(t *testing.T) {
		mt := mongotest.New(t)
		mt.AddMockResponses(
			bson.D{{Key: "ok", Value: 1}, {Key: "n", Value: 0}, {Key: "nModified", Value: 0}}, // UpdateOne (scenarios upsert)
			bson.D{{Key: "ok", Value: 1}, {Key: "n", Value: 1}, {Key: "nModified", Value: 1}}, // bumpVersion
		)
		s := mongodb.NewStoreFromClient(mt.Client, "mockwave")
		err := s.SaveScenario(domain.Scenario{ID: "sc1", Name: "n", RuleIDs: []string{"r1"},
			Phases: []domain.ScenarioPhase{{DurationSec: 10, FaultProfileID: "p"}}})
		require.NoError(mt, err)
	})
}

func TestStore_GetScenario_NotFound(t *testing.T) {
	t.Run("miss returns nil,nil", func(t *testing.T) {
		mt := mongotest.New(t)
		mt.AddMockResponses(mongotest.CreateCursorResponse(0, "mockwave.scenarios", mongotest.FirstBatch))
		s := mongodb.NewStoreFromClient(mt.Client, "mockwave")
		got, err := s.GetScenario("nope")
		require.NoError(mt, err)
		assert.Nil(mt, got)
	})
}

func TestStore_GetScenario_Hit(t *testing.T) {
	t.Run("hit decodes data", func(t *testing.T) {
		mt := mongotest.New(t)
		sc := domain.Scenario{ID: "sc1", Name: "n", RuleIDs: []string{"r1"},
			Phases: []domain.ScenarioPhase{{DurationSec: 10, FaultProfileID: "p"}}}
		mt.AddMockResponses(
			mongotest.CreateCursorResponse(1, "mockwave.scenarios", mongotest.FirstBatch,
				bson.D{{Key: "_id", Value: "sc1"}, {Key: "data", Value: sc}},
			),
			mongotest.CreateCursorResponse(0, "mockwave.scenarios", mongotest.NextBatch),
		)
		s := mongodb.NewStoreFromClient(mt.Client, "mockwave")
		got, err := s.GetScenario("sc1")
		require.NoError(mt, err)
		require.NotNil(mt, got)
		assert.Equal(mt, "n", got.Name)
	})
}

func TestStore_ListScenarios(t *testing.T) {
	t.Run("list", func(t *testing.T) {
		mt := mongotest.New(t)
		sc := domain.Scenario{ID: "sc1", Name: "n", RuleIDs: []string{"r1"},
			Phases: []domain.ScenarioPhase{{DurationSec: 10, FaultProfileID: "p"}}}
		mt.AddMockResponses(
			mongotest.CreateCursorResponse(1, "mockwave.scenarios", mongotest.FirstBatch,
				bson.D{{Key: "_id", Value: "sc1"}, {Key: "data", Value: sc}},
			),
			mongotest.CreateCursorResponse(0, "mockwave.scenarios", mongotest.NextBatch),
		)
		s := mongodb.NewStoreFromClient(mt.Client, "mockwave")
		list, err := s.ListScenarios()
		require.NoError(mt, err)
		require.Len(mt, list, 1)
		assert.Equal(mt, "sc1", list[0].ID)
	})
}

func TestStore_DeleteScenario(t *testing.T) {
	t.Run("delete + version bump", func(t *testing.T) {
		mt := mongotest.New(t)
		mt.AddMockResponses(
			bson.D{{Key: "ok", Value: 1}, {Key: "n", Value: 1}},                               // DeleteOne
			bson.D{{Key: "ok", Value: 1}, {Key: "n", Value: 1}, {Key: "nModified", Value: 1}}, // bumpVersion
		)
		s := mongodb.NewStoreFromClient(mt.Client, "mockwave")
		require.NoError(mt, s.DeleteScenario("sc1"))
	})
}
