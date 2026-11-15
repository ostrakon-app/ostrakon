// @title           Becounted API
// @version         1.0
// @description     Service de tracking d'événements avec authentification OSP (One Single Password)
// @termsOfService  https://becounted.io/terms

// @contact.name   Becounted Support
// @contact.email  support@becounted.io

// @license.name  MIT
// @license.url   https://opensource.org/licenses/MIT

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
// @tag.description Authentification (register, login, refresh, logout)

// @tag.name API Keys
// @tag.description Gestion des clés API pour accès programmatique

// @tag.name Triggers
// @tag.description Gestion des triggers d'événements

// @tag.name Events
// @tag.description Ingestion d'événements et statistiques

// @tag.name System
// @tag.description Health check et métriques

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
	Use:   "becounted",
	Short: "Becounted - Event tracking service",
	Long:  `Becounted is an event tracking service with OSP (One Single Password) authentication.`,
}

func main() {
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}
