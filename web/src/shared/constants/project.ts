export const REPO_URL = 'https://github.com/ostrakon-app/ostrakon';
export const DOCS_URL = 'https://docs.ostrakon.dev';

// Starlight serves English at the root and French under /fr. `path` starts and ends with a slash.
export const docsUrl = (language: string, path = '/'): string =>
  `${DOCS_URL}${language.toLowerCase().startsWith('fr') ? '/fr' : ''}${path}`;

export const CLI_RELEASES_URL = 'https://github.com/ostrakon-app/ostra/releases';
// TODO(R3): install.sh is not served from ostrakon.dev yet.
export const CLI_INSTALL_COMMAND = 'curl -fsSL https://ostrakon.dev/install.sh | sh';
export const LICENSE_URL = `${REPO_URL}/blob/main/LICENSE`;
