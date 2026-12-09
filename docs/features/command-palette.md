# Command Palette

## Aperçu

La Command Palette fournit une interface keyboard-driven pour naviguer rapidement et exécuter des actions dans l'application Ostrakon.

## Utilisation

| Raccourci | Action |
|-----------|--------|
| `Ctrl+K` (Windows/Linux) ou `Cmd+K` (macOS) | Ouvrir/fermer |
| `Escape` | Fermer |
| `↑` / `↓` | Naviguer entre les commandes |
| `Enter` | Exécuter la commande sélectionnée |
| Texte | Filtrer les commandes |

## Commandes disponibles

### Navigation
- **Dashboard** - Aller au tableau de bord principal
- **Explore** - Parcourir les triggers publics
- **Settings** - Ouvrir les paramètres
- **Documentation** - Voir la documentation API

### Actions rapides
- **Create Trigger** - Ouvrir le modal de création de trigger
- **Create API Key** - Générer une nouvelle clé API

### Thèmes
Changer de thème parmi :
- Default Dark / Light
- Catppuccin (Mocha, Latte, Frappe, Macchiato)
- Gruvbox Dark
- Nord
- Dracula
- Tokyo Night
- One Dark

### Langue
- English
- Français

### Paramètres rapides
- Account - Paramètres du compte
- Appearance - Apparence
- Security - Sécurité
- API Keys - Clés API
- Date Format - Format de date

### Guides (Documentation)
- Getting Started - Guide de démarrage rapide
- Authentication - Authentification par mot de passe et JWT
- API Keys - Gestion des clés API
- Triggers & Events - Création et gestion des triggers
- Real-time Events - Streaming temps réel (SSE)

### Référence API
- Authentication, API Keys, Triggers, Events
- Organizations, Team Members, Invitations
- Sharing & Access, Public API
- Real-time Streaming, System

## Architecture

### Fichiers
| Fichier | Description |
|---------|-------------|
| `src/presentation/stores/commandPaletteStore.ts` | Gestion d'état (Zustand) |
| `src/presentation/hooks/useCommandPalette.ts` | Hook interface |
| `src/presentation/components/ui/CommandPalette/` | Composants UI |

### Ajouter de nouvelles commandes

Pour ajouter une nouvelle commande, modifier le tableau `commandGroups` dans `CommandPalette.tsx` :

```typescript
{
  id: 'unique-command-id',
  name: t('commandPalette:commands.yourCommand'),
  icon: 'material_symbol_name',
  action: () => { /* your action */ },
  keywords: ['search', 'terms'],
}
```

## Internationalisation

Les traductions sont dans :
- `src/shared/i18n/locales/en/commandPalette.json`
- `src/shared/i18n/locales/fr/commandPalette.json`
