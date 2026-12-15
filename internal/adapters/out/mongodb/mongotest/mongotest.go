// Package mongotest provides a mock-backed mongo.Client for unit tests.
//
// It replaces the driver's mtest package, which is internal as of driver v2.
// It builds on the driver's x/ packages, which carry no API stability
// guarantee, so a driver upgrade may require changes here. Import it only from
// tests.
package mongotest

import (
	"testing"

	"github.com/stretchr/testify/require"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/x/mongo/driver/drivertest"
	"go.mongodb.org/mongo-driver/v2/x/mongo/driver/xoptions"
)

// BatchIdentifier names the batch field of a cursor response.
type BatchIdentifier string

const (
	FirstBatch BatchIdentifier = "firstBatch"
	NextBatch  BatchIdentifier = "nextBatch"
)

// T is a testing.T with a mongo.Client that replies from a queue of canned
// responses instead of talking to a server.
type T struct {
	*testing.T
	Client     *mongo.Client
	deployment *drivertest.MockDeployment
}

// New returns a T whose Client is disconnected when the test ends.
func New(t *testing.T) *T {
	t.Helper()
	md := drivertest.NewMockDeployment()
	opts := options.Client()
	require.NoError(t, xoptions.SetInternalClientOptions(opts, "deployment", md))
	client, err := mongo.Connect(opts)
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Disconnect(t.Context()) })
	return &T{T: t, Client: client, deployment: md}
}

// AddMockResponses queues server replies, consumed one per command.
func (t *T) AddMockResponses(responses ...bson.D) {
	t.deployment.AddResponses(responses...)
}

// CreateCursorResponse builds the reply to a find or getMore command. A
// cursorID of 0 marks the cursor as exhausted.
func CreateCursorResponse(cursorID int64, ns string, batch BatchIdentifier, docs ...bson.D) bson.D {
	items := bson.A{}
	for _, d := range docs {
		items = append(items, d)
	}
	return bson.D{
		{Key: "ok", Value: 1},
		{Key: "cursor", Value: bson.D{
			{Key: "id", Value: cursorID},
			{Key: "ns", Value: ns},
			{Key: string(batch), Value: items},
		}},
	}
}
