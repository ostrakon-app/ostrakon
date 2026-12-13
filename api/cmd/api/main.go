// @title           Ostrakon API
// @version         1.0
// @description     Event tracking service with username/email and password authentication

// @contact.name   Ostrakon
// @contact.email  security@ostrakon.dev

// @license.name  AGPL-3.0
// @license.url   https://github.com/ostrakon-app/ostrakon/blob/main/LICENSE

// @host      localhost:3000
// @BasePath  /api/v1

// @securityDefinitions.apikey BearerAuth
// @in header
// @name Authorization
// @description JWT Bearer token. Format: "Bearer {token}"

// @securityDefinitions.apikey ApiKeyAuth
// @in header
// @name X-API-Key
// @description API Key authentication. Format: "sk_..."

// @tag.name Auth
// @tag.description Authentication (register, login, refresh, logout)

// @tag.name OIDC
// @tag.description OpenID Connect login, account linking and step-up re-authentication

// @tag.name API Keys
// @tag.description API key management for programmatic access

// @tag.name Triggers
// @tag.description Event trigger management

// @tag.name Events
// @tag.description Event ingestion and statistics

// @tag.name System
// @tag.description Health check and metrics

// @tag.name Groups
// @tag.description Trigger groups management

// @tag.name Panes
// @tag.description Explore chart pane configurations

// @tag.name Account
// @tag.description Account information and settings

// @tag.name Public
// @tag.description Public endpoints (no authentication)

// @tag.name Sharing
// @tag.description Trigger sharing and permissions

// @tag.name SSE
// @tag.description Server-Sent Events for real-time updates

// @tag.name Tenants
// @tag.description Tenant (organization) management

// @tag.name Tenant Members
// @tag.description Tenant member management

// @tag.name Tenant Invitations
// @tag.description Tenant invitation management

package main

import (
	"os"

	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:   "ostrakon-api",
	Short: "Ostrakon - Event tracking service",
	Long:  `Ostrakon is an event tracking service with username/email and password authentication.`,
}

func main() {
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}
