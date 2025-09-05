package repo

import (
	"context"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/ticketmanager/api"

	"github.com/stretchr/testify/suite"
	"gorm.io/datatypes"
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
		Description: stringPtr("Test Description"),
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
		Comment:    stringPtr("Test comment"),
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
			Description: stringPtr("Description 1"),
			Status:      "TO_BE_PROCESSED",
			Type:        api.TicketTypeDataImport.String(),
			CreatorID:   1,
			ExtraInfo:   datatypes.JSON([]byte(`{"test": "data1"}`)),
		},
		{
			Title:       "Ticket 2",
			Description: stringPtr("Description 2"),
			Status:      "PROCESSING",
			Type:        api.TicketTypeModelImport.String(),
			CreatorID:   2,
			ExtraInfo:   datatypes.JSON([]byte(`{"test": "data2"}`)),
		},
		{
			Title:       "Ticket 3",
			Description: stringPtr("Description 3"),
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
		Title: stringPtr("Ticket 1"),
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

// Helper function to create string pointer
func stringPtr(s string) *string {
	return &s
}
