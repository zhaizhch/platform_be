// Package platformctl
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"

	commonapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/authmanager/dbmodel"
	"gitlab.bjuci.io/platform-be/internal/common/auth"
	"gitlab.bjuci.io/platform-be/internal/common/components"
	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/common/util"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/service"
	pbiam "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/authmanager"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

type CLI struct {
	commands map[string]Command
}

func printUsage(cli *CLI) {
	fmt.Println("Usage: platformctl <command> [options]")
	fmt.Println("\nCommands:")
	for name, cmd := range cli.commands {
		fmt.Printf("  %-10s %s\n", name, cmd.Description())
	}
	fmt.Println("\nUse 'platformctl <command> -h' for command usage.")
}

// Command the interface for sub-commands
type Command interface {
	Name() string
	Description() string
	Run() error
	ParseFlags(args []string) error
}

// InitCommand the subcommand "init"
type InitCommand struct {
	ConfigPath       string
	NewPassword      string
	TokenValidPeriod string
}

func (c *InitCommand) Name() string        { return "init" }
func (c *InitCommand) Description() string { return "Initialize the system" }
func (c *InitCommand) ParseFlags(args []string) error {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	fs.StringVar(&c.ConfigPath, "config-path", filepath.Join("configs", "*", "*", "*.yaml"),
		"Path to configuration file.")
	fs.StringVar(&c.NewPassword, "new-password", os.Getenv("NEW_PWD"), "Build-in admin's new password.")
	fs.StringVar(&c.TokenValidPeriod, "token-valid-period", "365D", "The valid period for service token.")

	if err := fs.Parse(args); err != nil {
		return err
	}

	if c.NewPassword == "" {
		return fmt.Errorf("new password must be specified")
	}

	return nil
}

func main() {
	cli := &CLI{
		commands: make(map[string]Command),
	}

	cli.commands["init"] = &InitCommand{}
	cli.commands["model"] = &ModelCommand{}

	if len(os.Args) < 2 {
		printUsage(cli)
		os.Exit(1)
	}

	cmdName := os.Args[1]
	cmd, exists := cli.commands[cmdName]
	if !exists {
		printUsage(cli)
		os.Exit(1)
	}

	// parse flags and run the subcommand
	if err := cmd.ParseFlags(os.Args[2:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			// with this err, it has printed sub-command's usage and exit directly
			os.Exit(1)
		}

		log.Printf("Error parsing flags: %v", err)
		printUsage(cli)
		os.Exit(1)
	}

	if err := cmd.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

// Run the "init" sub-command's logic
func (c *InitCommand) Run() error {
	componentsOpts := &components.Options{
		EnableDB: true,
	}
	var platformComponents components.PlatformComponents
	var err error
	if c.ConfigPath == "" {
		platformComponents, _ = components.NewPlatformComponents(nil, componentsOpts)
	} else {
		config.ParseConfigs(c.ConfigPath)
		platformComponents, err = components.NewPlatformComponents(config.GetConfig(), componentsOpts)
		if err != nil {
			zap.S().Panicf(fmt.Sprintf("Failed to do initialization: %s", err))
			os.Exit(1)
		}
	}
	db := platformComponents.GetDB()
	if db == nil {
		zap.S().Panicf(fmt.Sprintf("Failed to initialize DB"))
		os.Exit(1)
	}

	err = updAdminPass(db, c.NewPassword)
	if err != nil {
		zap.S().Panicf(fmt.Sprintf("Failed to update admin user's password: %s", err))
		os.Exit(1)
	}

	err = generateServiceToken(db, c.TokenValidPeriod)
	if err != nil {
		zap.S().Panicf(fmt.Sprintf("Failed to generate service token: %s", err))
		os.Exit(1)
	}
	return nil
}

// updAdminPass update build-in admin's password to newPassword
func updAdminPass(db *gorm.DB, newPassword string) error {
	iamDB := dbmodel.NewAuthDBModel()

	var colNames []dbmodel.UserColumn
	var colValues []interface{}

	newPassHash, err := util.BcryptHash(newPassword)
	if err != nil {
		return fmt.Errorf("failed to hash new password for user, %s", err.Error())
	}
	colNames = append(colNames, dbmodel.Password)
	colValues = append(colValues, newPassHash)
	err = iamDB.UpdateUser(db, commonapi.BuildInUserIDMap[commonapi.AdminUsername], colNames, colValues)
	if err != nil {
		return fmt.Errorf("failed to update password for user, %s", err.Error())
	}

	return nil
}

// generateServiceToken generate service token with build-in service user and print the token in stdout
func generateServiceToken(db *gorm.DB, validPeriod string) error {
	APIKeyService := service.NewAPIKeyService(db)

	keyData, err := APIKeyService.GenerateAPIKey(context.Background(), commonapi.ServiceTokenUserName,
		commonapi.BuildInUserIDMap[commonapi.ServiceTokenUserName],
		&pbiam.GetTokenRequest{
			ResponseType: auth.AuthzAPIKey,
			ValidPeriod:  validPeriod,
			Description:  "APIKey for internal services",
		})
	if err != nil {
		return fmt.Errorf("failed to generate service token, %s", err.Error())
	}

	fmt.Println("APIKey:", keyData.Key)

	return nil
}
