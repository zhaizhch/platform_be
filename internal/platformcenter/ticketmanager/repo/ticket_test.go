package repo

import (
	"context"
	"errors"
	"testing"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/common/util"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/ticketmanager/api"

	"github.com/stretchr/testify/suite"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

type TicketRepoSuite struct {
	*types.DatabaseSuite
	repo TicketRepo
}

func TestTicketRepo(t *testing.T) {
	s := &TicketRepoSuite{
		DatabaseSuite: types.NewDatabaseSuite(
			&api.Ticket{},
			&api.TicketLog{},
		),
	}
	suite.Run(t, s)
}

func (suite *TicketRepoSuite) SetupSuite() {
	suite.DatabaseSuite.SetupSuite()
	suite.repo = NewTicketRepo()
}

func (suite *TicketRepoSuite) TearDownSuite() {
	suite.DatabaseSuite.TearDownSuite()
}

func (suite *TicketRepoSuite) TestCreateTicket() {
	ctx := context.Background()
	ticket := &api.Ticket{
		Title:       "Test Ticket",
		Description: util.StringPtr("Test Description"),
		Status:      "TO_BE_PROCESSED",
		Type:        api.TicketTypeDataImport.String(),
		CreatorID:   1,
		ExtraInfo:   datatypes.JSON([]byte(`{"test": "data"}`)),
	}

	err := suite.repo.CreateTicket(ctx, suite.DB(), ticket)
	suite.NoError(err)
	suite.NotEmpty(ticket.ID)
	suite.NotZero(ticket.CreatedAt)
	suite.NotZero(ticket.UpdatedAt)

	// Verify ticket was created
	var found api.Ticket
	err = suite.DB().First(&found, "id = ?", ticket.ID).Error
	suite.NoError(err)
	suite.Equal(ticket.Title, found.Title)
	suite.Equal(ticket.Status, found.Status)
	suite.Equal(ticket.Type, found.Type)
}

func (suite *TicketRepoSuite) TestCreateTicketLog() {
	ctx := context.Background()
	ticketLog := &api.TicketLog{
		TicketID:   types.NewUUID(),
		OperatorID: 1,
		Action:     "CREATE",
		NewStatus:  "TO_BE_PROCESSED",
		Comment:    util.StringPtr("Test comment"),
	}

	err := suite.repo.CreateTicketLog(ctx, suite.DB(), ticketLog)
	suite.NoError(err)
	suite.NotZero(ticketLog.ID)
	suite.NotZero(ticketLog.CreatedAt)
	suite.NotZero(ticketLog.UpdatedAt)

	// Verify ticket log was created
	var found api.TicketLog
	err = suite.DB().First(&found, "id = ?", ticketLog.ID).Error
	suite.NoError(err)
	suite.Equal(ticketLog.TicketID, found.TicketID)
	suite.Equal(ticketLog.OperatorID, found.OperatorID)
	suite.Equal(ticketLog.Action, found.Action)
}

func (suite *TicketRepoSuite) TestListTickets() {
	ctx := context.Background()

	// Create test tickets
	tickets := []*api.Ticket{
		{
			Title:       "Ticket 1",
			Description: util.StringPtr("Description 1"),
			Status:      "TO_BE_PROCESSED",
			Type:        api.TicketTypeDataImport.String(),
			CreatorID:   1,
			ExtraInfo:   datatypes.JSON([]byte(`{"test": "data1"}`)),
		},
		{
			Title:       "Ticket 2",
			Description: util.StringPtr("Description 2"),
			Status:      "PROCESSING",
			Type:        api.TicketTypeModelImport.String(),
			CreatorID:   2,
			ExtraInfo:   datatypes.JSON([]byte(`{"test": "data2"}`)),
		},
		{
			Title:       "Ticket 3",
			Description: util.StringPtr("Description 3"),
			Status:      "TO_BE_PROCESSED",
			Type:        api.TicketTypeDataImport.String(),
			CreatorID:   1,
			ExtraInfo:   datatypes.JSON([]byte(`{"test": "data3"}`)),
		},
	}

	for _, ticket := range tickets {
		err := suite.repo.CreateTicket(ctx, suite.DB(), ticket)
		suite.NoError(err)
	}

	// Test basic listing
	params := &api.ListTicketsParams{
		Paging: types.Paging{
			Page:     1,
			PageSize: 10,
		},
	}

	result, total, err := suite.repo.ListTickets(ctx, suite.DB(), params)
	suite.NoError(err)
	suite.Equal(int64(3), total)
	suite.Len(result, 3)

	// Test filtering by type
	params.Types = []string{api.TicketTypeDataImport.String()}
	result, total, err = suite.repo.ListTickets(ctx, suite.DB(), params)
	suite.NoError(err)
	suite.Equal(int64(2), total)
	suite.Len(result, 2)
	for _, ticket := range result {
		suite.Equal(api.TicketTypeDataImport.String(), ticket.Type)
	}

	// Test filtering by status
	params = &api.ListTicketsParams{
		Statuses: []string{"TO_BE_PROCESSED"},
		Paging: types.Paging{
			Page:     1,
			PageSize: 10,
		},
	}
	result, total, err = suite.repo.ListTickets(ctx, suite.DB(), params)
	suite.NoError(err)
	suite.Equal(int64(2), total)
	suite.Len(result, 2)
	for _, ticket := range result {
		suite.Equal("TO_BE_PROCESSED", ticket.Status)
	}

	// Test filtering by creator
	params = &api.ListTicketsParams{
		CreatorID: 1,
		Paging: types.Paging{
			Page:     1,
			PageSize: 10,
		},
	}
	result, total, err = suite.repo.ListTickets(ctx, suite.DB(), params)
	suite.NoError(err)
	suite.Equal(int64(2), total)
	suite.Len(result, 2)
	for _, ticket := range result {
		suite.Equal(int64(1), ticket.CreatorID)
	}

	// Test title search
	params = &api.ListTicketsParams{
		Title: util.StringPtr("Ticket 1"),
		Paging: types.Paging{
			Page:     1,
			PageSize: 10,
		},
	}
	result, total, err = suite.repo.ListTickets(ctx, suite.DB(), params)
	suite.NoError(err)
	suite.Equal(int64(1), total)
	suite.Len(result, 1)
	suite.Equal("Ticket 1", result[0].Title)

	// Test pagination
	params = &api.ListTicketsParams{
		Paging: types.Paging{
			Page:     1,
			PageSize: 2,
		},
	}
	result, total, err = suite.repo.ListTickets(ctx, suite.DB(), params)
	suite.NoError(err)
	suite.Equal(int64(3), total)
	suite.Len(result, 2)

	params.Page = 2
	result, total, err = suite.repo.ListTickets(ctx, suite.DB(), params)
	suite.NoError(err)
	suite.Equal(int64(3), total)
	suite.Len(result, 1)
}

func (suite *TicketRepoSuite) TestGetTicketByID() {
	ctx := context.Background()

	// Create a test ticket
	ticket := &api.Ticket{
		Title:       "Test Ticket",
		Description: util.StringPtr("Test Description"),
		Status:      "TO_BE_PROCESSED",
		Type:        api.TicketTypeDataImport.String(),
		CreatorID:   1,
		ExtraInfo:   datatypes.JSON([]byte(`{"test": "data"}`)),
	}

	err := suite.repo.CreateTicket(ctx, suite.DB(), ticket)
	suite.NoError(err)

	// Test successful retrieval
	found, err := suite.repo.GetTicketByID(ctx, suite.DB(), ticket.ID)
	suite.NoError(err)
	suite.NotNil(found)
	suite.Equal(ticket.ID, found.ID)
	suite.Equal(ticket.Title, found.Title)
	suite.Equal(ticket.Status, found.Status)
	suite.Equal(ticket.Type, found.Type)
	suite.Equal(ticket.CreatorID, found.CreatorID)

	// Test ticket not found
	nonExistentID := types.NewUUID()
	_, err = suite.repo.GetTicketByID(ctx, suite.DB(), nonExistentID)
	suite.Error(err)
	suite.True(errors.Is(err, gorm.ErrRecordNotFound))
}

func (suite *TicketRepoSuite) TestGetTicketLogs() {
	ctx := context.Background()

	// Create a test ticket
	ticket := &api.Ticket{
		Title:       "Test Ticket",
		Description: util.StringPtr("Test Description"),
		Status:      "TO_BE_PROCESSED",
		Type:        api.TicketTypeDataImport.String(),
		CreatorID:   1,
		ExtraInfo:   datatypes.JSON([]byte(`{"test": "data"}`)),
	}

	err := suite.repo.CreateTicket(ctx, suite.DB(), ticket)
	suite.NoError(err)

	// Create test ticket logs
	logs := []*api.TicketLog{
		{
			TicketID:   ticket.ID,
			OperatorID: 1,
			Action:     "CREATE",
			NewStatus:  "TO_BE_PROCESSED",
			Comment:    util.StringPtr("Initial creation"),
		},
		{
			TicketID:   ticket.ID,
			OperatorID: 2,
			Action:     "ACCEPT",
			OldStatus:  util.StringPtr("TO_BE_PROCESSED"),
			NewStatus:  "PROCESSING",
			Comment:    util.StringPtr("Accepted by admin"),
		},
		{
			TicketID:   ticket.ID,
			OperatorID: 2,
			Action:     "COMPLETE",
			OldStatus:  util.StringPtr("PROCESSING"),
			NewStatus:  "TO_BE_ACCEPTED",
			Comment:    util.StringPtr("Completed by admin"),
		},
	}

	// Create logs with different timestamps to test ordering
	for i, log := range logs {
		err := suite.repo.CreateTicketLog(ctx, suite.DB(), log)
		suite.NoError(err)
		// Ensure different timestamps by adding milliseconds
		time.Sleep(time.Millisecond * time.Duration(i+1))
	}

	// Test successful retrieval
	foundLogs, err := suite.repo.GetTicketLogs(ctx, suite.DB(), ticket.ID)
	suite.NoError(err)
	suite.Len(foundLogs, 3)

	// Verify logs are ordered by created_at DESC (most recent first)
	for i := 0; i < len(foundLogs)-1; i++ {
		suite.True(
			foundLogs[i].CreatedAt.After(foundLogs[i+1].CreatedAt) ||
				foundLogs[i].CreatedAt.Equal(foundLogs[i+1].CreatedAt),
		)
	}

	// Verify log content
	suite.Equal("COMPLETE", foundLogs[0].Action) // Most recent
	suite.Equal("ACCEPT", foundLogs[1].Action)
	suite.Equal("CREATE", foundLogs[2].Action) // Oldest

	// Test with non-existent ticket ID
	nonExistentID := types.NewUUID()
	emptyLogs, err := suite.repo.GetTicketLogs(ctx, suite.DB(), nonExistentID)
	suite.NoError(err)
	suite.Len(emptyLogs, 0)
}

func (suite *TicketRepoSuite) TestUpdateTicketStatus() {
	ctx := context.Background()

	// Create a test ticket
	ticket := &api.Ticket{
		Title:       "Test Ticket",
		Description: util.StringPtr("Test Description"),
		Status:      "TO_BE_PROCESSED",
		Type:        api.TicketTypeDataImport.String(),
		CreatorID:   1,
		ExtraInfo:   datatypes.JSON([]byte(`{"test": "data"}`)),
	}

	err := suite.repo.CreateTicket(ctx, suite.DB(), ticket)
	suite.NoError(err)

	// Test status update without admin operator
	newStatus := "PROCESSING"
	fields := map[string]interface{}{
		"status": newStatus,
	}
	err = suite.repo.UpdateTicketFields(ctx, suite.DB(), ticket.ID, fields)
	suite.NoError(err)

	// Verify the update
	updatedTicket, err := suite.repo.GetTicketByID(ctx, suite.DB(), ticket.ID)
	suite.NoError(err)
	suite.Equal(newStatus, updatedTicket.Status)
	suite.Equal(int64(0), updatedTicket.AdminOperatorID) // Should remain 0

	// Test status update with admin operator
	adminOperatorID := int64(123)
	newStatus = "TO_BE_ACCEPTED"
	fields = map[string]interface{}{
		"status":            newStatus,
		"admin_operator_id": adminOperatorID,
	}
	err = suite.repo.UpdateTicketFields(ctx, suite.DB(), ticket.ID, fields)
	suite.NoError(err)

	// Verify the update
	updatedTicket, err = suite.repo.GetTicketByID(ctx, suite.DB(), ticket.ID)
	suite.NoError(err)
	suite.Equal(newStatus, updatedTicket.Status)
	suite.Equal(adminOperatorID, updatedTicket.AdminOperatorID)

	// Test update with non-existent ticket ID (should not error)
	nonExistentID := types.NewUUID()
	err = suite.repo.UpdateTicketFields(ctx, suite.DB(), nonExistentID, map[string]interface{}{"status": "CLOSE"})
	suite.NoError(err)

	// Verify original ticket wasn't affected
	updatedTicket, err = suite.repo.GetTicketByID(ctx, suite.DB(), ticket.ID)
	suite.NoError(err)
	suite.Equal("TO_BE_ACCEPTED", updatedTicket.Status) // Should remain unchanged
	suite.Equal(adminOperatorID, updatedTicket.AdminOperatorID)
}
