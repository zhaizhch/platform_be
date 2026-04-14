// Package business implements the read-side business logic for the LabelManager API-Server.
// It is responsible for querying label task data and is only used by the APIServer (multi-pod).
// Write operations are NOT handled here; they are forwarded to the Controller via gRPC.
package business
