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

  it('returns null for an unknown guide', () => {
    expect(getGuideMarkdown('does-not-exist')).toBeNull();
  });

  it('bundles the repo API overview markdown', () => {
    expect(getApiOverviewMarkdown()).toContain('# API Overview');
  });
});
