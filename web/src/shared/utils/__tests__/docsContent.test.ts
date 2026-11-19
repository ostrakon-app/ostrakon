import { getApiOverviewMarkdown, getGuideMarkdown } from '../docsContent';

describe('docsContent', () => {
  it('bundles the repo guides markdown', () => {
    const markdown = getGuideMarkdown('getting-started');

    expect(markdown).toContain('# Getting Started');
    expect(markdown).toContain('## Prérequis');
  });

  it('bundles the CLI guide', () => {
    expect(getGuideMarkdown('cli')).toContain('bctl');
  });

  it('tells API key users that sending events needs trigger:hit, not trigger:write', () => {
    for (const slug of ['api-keys', 'getting-started']) {
      const markdown = getGuideMarkdown(slug) ?? '';
      expect(markdown).not.toContain('events:write');
    }
    const apiKeys = getGuideMarkdown('api-keys') ?? '';
    expect(apiKeys).toContain('trigger:hit:*');
    expect(apiKeys).not.toMatch(/trigger:write:\*`\s*\|\s*Créer des événements/);
  });

  it('returns null for an unknown guide', () => {
    expect(getGuideMarkdown('does-not-exist')).toBeNull();
  });

  it('bundles the repo API overview markdown', () => {
    expect(getApiOverviewMarkdown()).toContain('# API Overview');
  });
});
