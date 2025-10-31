// Package ticketclient provides client functions for interacting with the ticket manager service.
// It includes functions for creating different types of tickets.
package ticketclient

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/ticketmanager"
)

// DataImportTicketRequest contains all the parameters needed to create a data import ticket
type DataImportTicketRequest struct {
	Header      *pbcommon.Header
	Title       string
	Description string
	DatasetID   types.UUID
	VersionID   types.UUID
	Category    string
	Format      string
	Path        string
	Size        int64
	Comment     *string
}

// CreateDataImportTicket creates a data import ticket with the provided request
func CreateDataImportTicket(
	ctx context.Context,
	req *DataImportTicketRequest,
	ticketManagerClient pb.TicketManagerServiceClient,
) (string, error) {
	logger := trace.GetLogger(ctx)
	// Prepare the request
	request := &pb.CreateTicketRequest{
		Header:      req.Header,
		Title:       req.Title,
		Description: req.Description,
		Type:        pb.TicketType_DATA_IMPORT,
		Comment:     "",
		ExtraInfo: &pb.CreateTicketRequest_DataImportInfo{
			DataImportInfo: &pb.DataImportCreateInfo{
				DatasetId: req.DatasetID.String(),
				VersionId: req.VersionID.String(),
				Category:  req.Category,
				Format:    req.Format,
				Path:      req.Path,
				Size:      req.Size,
			},
		},
	}

	// Set comment if provided
	if req.Comment != nil {
		request.Comment = *req.Comment
	}

	// Log the request for debugging
	logger.Debugf("CreateDataImportTicket request: %+v", request)

	// Call the CreateTicket RPC method
	response, err := ticketManagerClient.CreateTicket(ctx, request)
	if err != nil {
		return "", err
	}

	return response.Id, nil
}
